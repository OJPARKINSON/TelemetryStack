package questdb

import (
	"bytes"
	"context"
	"math"
	"testing"
	"time"
)

func newOfflineQwpSender() *qwpLineSender {
	return &qwpLineSender{
		tableBuffers:     make(map[string]*qwpTableBuffer),
		globalSymbols:    make(map[string]int32),
		maxSentSymbolId:  -1,
		batchMaxSymbolId: -1,
	}
}

func encodeOffline(s *qwpLineSender, table string) []byte {
	var e qwpEncoder
	return bytes.Clone(e.encodeTableWithDeltaDict(s.tableBuffers[table], s.globalSymbolList, -1, s.batchMaxSymbolId))
}

// AppendColumns must buffer exactly what the row API buffers for the same rows, including a
// column one call omits (null-filled), NaN values and symbol runs.
func TestAppendColumnsMatchesRowAPI(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 12, 15, 19, 0, 0, 0, time.UTC)
	ts := func(i int) time.Time { return base.Add(time.Duration(i) * time.Second / 60) }
	speed := func(i int) float64 {
		if i == 3 {
			return math.NaN()
		}
		return 40 + float64(i)
	}
	lap := func(i int) string { return []string{"1", "1", "2", "2", "2"}[i] }

	rows := newOfflineQwpSender()
	for i := range 5 {
		r := rows.Table("ticks").Symbol("session_id", "s1").Symbol("lap_id", lap(i)).Float64Column("speed", speed(i))
		if i < 3 { // gear only on the first call's rows
			r = r.Int64Column("gear", int64(i))
		}
		if err := r.At(ctx, ts(i)); err != nil {
			t.Fatal(err)
		}
	}

	bulk := newOfflineQwpSender()
	call := func(from, to int, withGear bool) {
		var micros []int64
		var sess, laps []string
		var sp []float64
		var gear []int64
		for i := from; i < to; i++ {
			micros = append(micros, ts(i).UnixMicro())
			sess, laps, sp = append(sess, "s1"), append(laps, lap(i)), append(sp, speed(i))
			gear = append(gear, int64(i))
		}
		cols := []QwpBulkColumn{{Name: "session_id", Sym: sess}, {Name: "lap_id", Sym: laps}, {Name: "speed", F64: sp}}
		if withGear {
			cols = append(cols, QwpBulkColumn{Name: "gear", I64: gear})
		}
		if err := bulk.AppendColumns("ticks", micros, cols); err != nil {
			t.Fatal(err)
		}
	}
	call(0, 3, true)
	call(3, 5, false)

	if !bytes.Equal(encodeOffline(rows, "ticks"), encodeOffline(bulk, "ticks")) {
		t.Fatal("bulk frame differs from the row API's")
	}
	if rows.pendingRowCount != bulk.pendingRowCount || rows.batchMaxSymbolId != bulk.batchMaxSymbolId {
		t.Fatalf("bookkeeping differs: rows %d/%d, bulk %d/%d", rows.pendingRowCount, rows.batchMaxSymbolId, bulk.pendingRowCount, bulk.batchMaxSymbolId)
	}
}

// A bad call adds no rows and leaves the sender usable.
func TestAppendColumnsRollsBackOnError(t *testing.T) {
	s := newOfflineQwpSender()
	ok := []QwpBulkColumn{{Name: "speed", F64: []float64{1, 2}}}
	if err := s.AppendColumns("ticks", []int64{1, 2}, ok); err != nil {
		t.Fatal(err)
	}
	bad := []QwpBulkColumn{{Name: "speed", F64: []float64{3, 4}}, {Name: "rpm", F64: []float64{5}}}
	if err := s.AppendColumns("ticks", []int64{3, 4}, bad); err == nil {
		t.Fatal("want a length error")
	}
	if got := s.tableBuffers["ticks"].rowCount; got != 2 {
		t.Fatalf("rowCount %d after a failed call, want 2", got)
	}
	if err := s.AppendColumns("ticks", []int64{3, 4}, ok); err != nil {
		t.Fatalf("sender unusable after a failed call: %v", err)
	}
}
