package questdb

import (
	"context"
	"log"
	"math"
	"time"

	"github.com/ojparkinson/telemetryService/internal/domain"
	"github.com/ojparkinson/telemetryService/internal/metrics"
	qdb "github.com/questdb/go-questdb-client/v4"
)

func gearToInt64(g uint32) int64 {
	if g == math.MaxUint32 {
		return -1
	}
	return int64(g)
}

func (r *Repository) WriteBatch(ctx context.Context, records []*domain.TelemetryPoint) error {
	if len(records) == 0 {
		return nil
	}

	start := time.Now()
	metrics.RecordsReceivedTotal.Add(float64(len(records)))
	metrics.BatchSizeRecords.Observe(float64(len(records)))

	if usePgwire {
		if err := r.writeBatchPgwire(ctx, records); err != nil {
			log.Printf("Failed to write telemetry batch over pgwire: %v", err)
			metrics.DBWriteErrors.Inc()
			metrics.DBWriteDuration.Observe(time.Since(start).Seconds())
			return err
		}
		metrics.DBWriteDuration.Observe(time.Since(start).Seconds())
		metrics.RecordsWrittenTotal.Add(float64(len(records)))
		return nil
	}

	sender := r.writers.Get()
	defer r.writers.Return(sender)

	if bulk, ok := sender.(qdb.QwpBulkAppender); ok {
		if err := writeColumns(ctx, sender, bulk, records); err != nil {
			log.Printf("Failed to write telemetry batch: %v", err)
			metrics.DBWriteErrors.Inc()
			metrics.DBWriteDuration.Observe(time.Since(start).Seconds())
			return err
		}
		metrics.DBWriteDuration.Observe(time.Since(start).Seconds())
		metrics.RecordsWrittenTotal.Add(float64(len(records)))
		return nil
	}

	for _, rec := range records {
		err := sender.Table("TelemetryTicks").
			Symbol("session_id", rec.SessionID).
			Symbol("track_name", rec.TrackName).
			Symbol("track_id", rec.TrackID).
			Symbol("lap_id", rec.LapID).
			Symbol("session_num", rec.SessionNum).
			Symbol("session_type", rec.SessionType).
			Symbol("session_name", rec.SessionName).
			Symbol("car_id", rec.CarID).
			Int64Column("gear", gearToInt64(rec.Gear)).
			Int64Column("player_car_position", int64(rec.PlayerCarPosition)).
			Float64Column("speed", rec.Speed).
			Float64Column("lap_dist_pct", rec.LapDistPct).
			Float64Column("session_time", rec.SessionTime).
			Float64Column("lat", rec.Lat).
			Float64Column("lon", rec.Lon).
			Float64Column("lap_current_lap_time", rec.LapCurrentLapTime).
			Float64Column("lapLastLapTime", rec.LapLastLapTime).
			Float64Column("lapDeltaToBestLap", rec.LapDeltaToBestLap).
			Float64Column("throttle", rec.Throttle).
			Float64Column("brake", rec.Brake).
			Float64Column("steering_wheel_angle", rec.SteeringWheelAngle).
			Float64Column("rpm", rec.RPM).
			Float64Column("velocity_x", rec.VelocityX).
			Float64Column("velocity_y", rec.VelocityY).
			Float64Column("velocity_z", rec.VelocityZ).
			Float64Column("fuel_level", rec.FuelLevel).
			Float64Column("alt", rec.Alt).
			Float64Column("lat_accel", rec.LatAccel).
			Float64Column("long_accel", rec.LongAccel).
			Float64Column("vert_accel", rec.VertAccel).
			Float64Column("pitch", rec.Pitch).
			Float64Column("roll", rec.Roll).
			Float64Column("yaw", rec.Yaw).
			Float64Column("yaw_north", rec.YawNorth).
			Float64Column("voltage", rec.Voltage).
			Float64Column("waterTemp", rec.WaterTemp).
			Float64Column("lFpressure", rec.LFpressure).
			Float64Column("rFpressure", rec.RFpressure).
			Float64Column("lRpressure", rec.LRpressure).
			Float64Column("rRpressure", rec.RRpressure).
			Float64Column("lFtempM", rec.LFtempM).
			Float64Column("rFtempM", rec.RFtempM).
			Float64Column("lRtempM", rec.LRtempM).
			Float64Column("rRtempM", rec.RRtempM).
			At(ctx, rec.Timestamp)

		if err != nil {
			log.Printf("Failed to write telemetry record: %v", err)
			return err
		}
	}

	if err := sender.Flush(ctx); err != nil {
		log.Printf("Failed to flush telemetry batch: %v", err)
		metrics.DBWriteErrors.Inc()
		metrics.DBWriteDuration.Observe(time.Since(start).Seconds())
		return err
	}

	metrics.DBWriteDuration.Observe(time.Since(start).Seconds())
	metrics.RecordsWrittenTotal.Add(float64(len(records)))
	return nil
}

// qwpChunkRows is rows per QWP frame: the client's own default auto-flush, which measured faster
// than bigger frames (learnings/ingest-10x.md).
const qwpChunkRows = 1000

type symCol struct {
	name string
	get  func(*domain.TelemetryPoint) string
}

type f64Col struct {
	name string
	get  func(*domain.TelemetryPoint) float64
}

// Same columns, names and order as the row path below.
var qwpSymCols = []symCol{
	{"session_id", func(p *domain.TelemetryPoint) string { return p.SessionID }},
	{"track_name", func(p *domain.TelemetryPoint) string { return p.TrackName }},
	{"track_id", func(p *domain.TelemetryPoint) string { return p.TrackID }},
	{"lap_id", func(p *domain.TelemetryPoint) string { return p.LapID }},
	{"session_num", func(p *domain.TelemetryPoint) string { return p.SessionNum }},
	{"session_type", func(p *domain.TelemetryPoint) string { return p.SessionType }},
	{"session_name", func(p *domain.TelemetryPoint) string { return p.SessionName }},
	{"car_id", func(p *domain.TelemetryPoint) string { return p.CarID }},
}

var qwpF64Cols = []f64Col{
	{"speed", func(p *domain.TelemetryPoint) float64 { return p.Speed }},
	{"lap_dist_pct", func(p *domain.TelemetryPoint) float64 { return p.LapDistPct }},
	{"session_time", func(p *domain.TelemetryPoint) float64 { return p.SessionTime }},
	{"lat", func(p *domain.TelemetryPoint) float64 { return p.Lat }},
	{"lon", func(p *domain.TelemetryPoint) float64 { return p.Lon }},
	{"lap_current_lap_time", func(p *domain.TelemetryPoint) float64 { return p.LapCurrentLapTime }},
	{"lapLastLapTime", func(p *domain.TelemetryPoint) float64 { return p.LapLastLapTime }},
	{"lapDeltaToBestLap", func(p *domain.TelemetryPoint) float64 { return p.LapDeltaToBestLap }},
	{"throttle", func(p *domain.TelemetryPoint) float64 { return p.Throttle }},
	{"brake", func(p *domain.TelemetryPoint) float64 { return p.Brake }},
	{"steering_wheel_angle", func(p *domain.TelemetryPoint) float64 { return p.SteeringWheelAngle }},
	{"rpm", func(p *domain.TelemetryPoint) float64 { return p.RPM }},
	{"velocity_x", func(p *domain.TelemetryPoint) float64 { return p.VelocityX }},
	{"velocity_y", func(p *domain.TelemetryPoint) float64 { return p.VelocityY }},
	{"velocity_z", func(p *domain.TelemetryPoint) float64 { return p.VelocityZ }},
	{"fuel_level", func(p *domain.TelemetryPoint) float64 { return p.FuelLevel }},
	{"alt", func(p *domain.TelemetryPoint) float64 { return p.Alt }},
	{"lat_accel", func(p *domain.TelemetryPoint) float64 { return p.LatAccel }},
	{"long_accel", func(p *domain.TelemetryPoint) float64 { return p.LongAccel }},
	{"vert_accel", func(p *domain.TelemetryPoint) float64 { return p.VertAccel }},
	{"pitch", func(p *domain.TelemetryPoint) float64 { return p.Pitch }},
	{"roll", func(p *domain.TelemetryPoint) float64 { return p.Roll }},
	{"yaw", func(p *domain.TelemetryPoint) float64 { return p.Yaw }},
	{"yaw_north", func(p *domain.TelemetryPoint) float64 { return p.YawNorth }},
	{"voltage", func(p *domain.TelemetryPoint) float64 { return p.Voltage }},
	{"waterTemp", func(p *domain.TelemetryPoint) float64 { return p.WaterTemp }},
	{"lFpressure", func(p *domain.TelemetryPoint) float64 { return p.LFpressure }},
	{"rFpressure", func(p *domain.TelemetryPoint) float64 { return p.RFpressure }},
	{"lRpressure", func(p *domain.TelemetryPoint) float64 { return p.LRpressure }},
	{"rRpressure", func(p *domain.TelemetryPoint) float64 { return p.RRpressure }},
	{"lFtempM", func(p *domain.TelemetryPoint) float64 { return p.LFtempM }},
	{"rFtempM", func(p *domain.TelemetryPoint) float64 { return p.RFtempM }},
	{"lRtempM", func(p *domain.TelemetryPoint) float64 { return p.LRtempM }},
	{"rRtempM", func(p *domain.TelemetryPoint) float64 { return p.RRtempM }},
}

// writeColumns transposes records into columns and appends them to QWP in chunks, one frame each.
func writeColumns(ctx context.Context, sender qdb.LineSender, bulk qdb.QwpBulkAppender, records []*domain.TelemetryPoint) error {
	n := min(len(records), qwpChunkRows)
	cols := make([]qdb.QwpBulkColumn, 0, len(qwpSymCols)+2+len(qwpF64Cols))
	for _, c := range qwpSymCols {
		cols = append(cols, qdb.QwpBulkColumn{Name: c.name, Sym: make([]string, n)})
	}
	cols = append(cols, qdb.QwpBulkColumn{Name: "gear", I64: make([]int64, n)},
		qdb.QwpBulkColumn{Name: "player_car_position", I64: make([]int64, n)})
	for _, c := range qwpF64Cols {
		cols = append(cols, qdb.QwpBulkColumn{Name: c.name, F64: make([]float64, n)})
	}
	ts := make([]int64, n)

	for len(records) > 0 {
		chunk := records[:min(len(records), qwpChunkRows)]
		records = records[len(chunk):]
		k := len(chunk)
		ci := 0
		for _, c := range qwpSymCols {
			col := cols[ci].Sym[:k]
			for i, p := range chunk {
				col[i] = c.get(p)
			}
			cols[ci].Sym = col
			ci++
		}
		gear, pos := cols[ci].I64[:k], cols[ci+1].I64[:k]
		for i, p := range chunk {
			gear[i], pos[i] = gearToInt64(p.Gear), int64(p.PlayerCarPosition)
		}
		cols[ci].I64, cols[ci+1].I64 = gear, pos
		ci += 2
		for _, c := range qwpF64Cols {
			col := cols[ci].F64[:k]
			for i, p := range chunk {
				col[i] = c.get(p)
			}
			cols[ci].F64 = col
			ci++
		}
		ts = ts[:k]
		for i, p := range chunk {
			ts[i] = p.Timestamp.UnixMicro()
		}
		if err := bulk.AppendColumns("TelemetryTicks", ts, cols); err != nil {
			return err
		}
		if err := sender.Flush(ctx); err != nil {
			return err
		}
	}
	return nil
}
