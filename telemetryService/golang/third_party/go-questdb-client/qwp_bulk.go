package questdb

// Local addition to go-questdb-client v4.3.1 (telemetryService fork, see README.fork.md):
// a bulk append for the QWP sender. The row API validates the column name and looks the
// column up on every value; AppendColumns does that once per column per call.

import (
	"encoding/binary"
	"fmt"
	"math"
)

// QwpBulkColumn is one column of an AppendColumns call. Set exactly one of F64, I64 or Sym,
// with one entry per row.
type QwpBulkColumn struct {
	Name string
	F64  []float64 // DOUBLE
	I64  []int64   // LONG
	Sym  []string  // SYMBOL
}

// QwpBulkAppender is implemented by the QWP sender returned by NewLineSender(WithQwp()).
type QwpBulkAppender interface {
	AppendColumns(table string, tsMicros []int64, cols []QwpBulkColumn) error
}

// AppendColumns appends len(tsMicros) rows to table, as if each row had been written with
// Table/Symbol/Float64Column/Int64Column/At. Columns the table already buffers but cols omits
// are null-filled. Nothing is flushed: callers Flush, and keep each call well under the
// server's batch cap (a frame over it is dropped at flush time). On error no row is added.
func (s *qwpLineSender) AppendColumns(table string, tsMicros []int64, cols []QwpBulkColumn) error {
	n := len(tsMicros)
	if n == 0 {
		return nil
	}
	if s.closed.Load() {
		return errClosedSenderAt
	}
	if s.Table(table); s.lastErr != nil {
		err := s.lastErr
		s.lastErr = nil
		return err
	}
	tb := s.currentTable
	before := tb.approxDataSize()
	fail := func(err error) error {
		tb.cancelRow()
		s.cachedDesignatedTs = nil
		s.hasTable = false
		s.currentTable = nil
		return err
	}

	for _, c := range cols {
		if err := qwpValidateColumnName(c.Name, s.fileNameLimit); err != nil {
			return fail(err)
		}
		var typ qwpTypeCode
		var got int
		switch {
		case c.F64 != nil:
			typ, got = qwpTypeDouble, len(c.F64)
		case c.I64 != nil:
			typ, got = qwpTypeLong, len(c.I64)
		case c.Sym != nil:
			typ, got = qwpTypeSymbol, len(c.Sym)
		default:
			return fail(fmt.Errorf("qwp: bulk column %q has no values", c.Name))
		}
		if got != n {
			return fail(fmt.Errorf("qwp: bulk column %q has %d values, want %d", c.Name, got, n))
		}
		col, err := tb.getOrCreateColumn(c.Name, typ, true)
		if err != nil {
			return fail(err)
		}
		switch typ {
		case qwpTypeDouble:
			col.appendWords(n, func(i int) uint64 { return math.Float64bits(c.F64[i]) })
		case qwpTypeLong:
			col.appendWords(n, func(i int) uint64 { return uint64(c.I64[i]) })
		case qwpTypeSymbol:
			prev, prevID := "", int32(-1)
			for _, v := range c.Sym {
				if prevID < 0 || v != prev { // values come in runs; look each run up once
					id, err := s.bulkSymbolID(v)
					if err != nil {
						return fail(err)
					}
					prev, prevID = v, id
				}
				col.addSymbolID(prevID)
			}
		}
	}

	ts, err := tb.getOrCreateDesignatedTimestamp(qwpTypeTimestamp)
	if err != nil {
		return fail(err)
	}
	if ts.rowCount > tb.rowCount {
		return fail(fmt.Errorf("qwp: designated timestamp already set for current row"))
	}
	ts.appendWords(n, func(i int) uint64 { return uint64(tsMicros[i]) })

	// Null-fill columns this call didn't set, as commitRow does per row.
	for _, col := range tb.columns {
		for col.rowCount < tb.rowCount+n {
			col.addNull()
		}
	}
	tb.rowCount += n
	tb.committedColumnCount = len(tb.columns)
	tb.columnAccessCursor = 0

	s.pendingBytes += tb.approxDataSize() - before
	s.pendingRowCount += n
	s.hasTable = false
	s.currentTable = nil
	return nil
}

// appendWords appends n 8-byte values to a fixed-width column in one grow.
func (c *qwpColumnBuffer) appendWords(n int, word func(int) uint64) {
	off := len(c.fixedData)
	c.fixedData = append(c.fixedData, make([]byte, 8*n)...)
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint64(c.fixedData[off+8*i:], word(i))
	}
	c.trackDataGrowth(8 * n)
	c.rowCount += n
}

// bulkSymbolID is Symbol's dictionary lookup and insert, with the same limits.
func (s *qwpLineSender) bulkSymbolID(val string) (int32, error) {
	if err := qwpValidateSymbolValue(val); err != nil {
		return 0, err
	}
	if id, ok := s.globalSymbols[val]; ok {
		s.batchMaxSymbolId = max(s.batchMaxSymbolId, int(id)) // per flush, so existing ids count too
		return id, nil
	}
	if len(s.globalSymbolList) >= qwpMaxSymbolDictionarySize {
		return 0, fmt.Errorf("qwp: global symbol dictionary is full (%d values)", qwpMaxSymbolDictionarySize)
	}
	if s.persistedSymbolDict != nil {
		if limit := qwpSfSymbolDictLimits.load().maxFileBytes; qwpSfSymbolDictHeaderSize+s.symbolDictBound+qwpSfSymbolDictEntryBound(val) > limit {
			return 0, fmt.Errorf("qwp: global symbol dictionary file is full (%d bytes)", limit)
		}
	}
	id := int32(len(s.globalSymbolList))
	s.globalSymbols[val] = id
	s.globalSymbolList = append(s.globalSymbolList, val)
	s.symbolDictBound += qwpSfSymbolDictEntryBound(val)
	s.batchMaxSymbolId = max(s.batchMaxSymbolId, int(id))
	return id, nil
}
