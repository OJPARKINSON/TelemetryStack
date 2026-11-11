package questdb

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/ojparkinson/telemetryService/internal/domain"
)

var usePgwire = os.Getenv("QUESTDB_PROTOCOL") == "pgwire"

const pgChunkRows = 1000 // rows per pipelined batch (one Sync each)

// Same columns and order as the ILP path in writer.go.
var pgColumns = []string{
	"session_id", "track_name", "track_id", "lap_id", "session_num", "session_type", "session_name", "car_id",
	"gear", "player_car_position",
	"speed", "lap_dist_pct", "session_time", "lat", "lon", "lap_current_lap_time", "lapLastLapTime",
	"lapDeltaToBestLap", "throttle", "brake", "steering_wheel_angle", "rpm", "velocity_x", "velocity_y",
	"velocity_z", "fuel_level", "alt", "lat_accel", "long_accel", "vert_accel", "pitch", "roll", "yaw",
	"yaw_north", "voltage", "waterTemp", "lFpressure", "rFpressure", "lRpressure", "rRpressure",
	"lFtempM", "rFtempM", "lRtempM", "rRtempM", "timestamp",
}

var pgInsert = func() string {
	ph := make([]string, len(pgColumns))
	for i := range ph {
		ph[i] = fmt.Sprintf("$%d", i+1)
	}
	return fmt.Sprintf("INSERT INTO TelemetryTicks (%s) VALUES (%s)", strings.Join(pgColumns, ", "), strings.Join(ph, ", "))
}()

func pgArgs(rec *domain.TelemetryPoint) []any {
	return []any{
		rec.SessionID, rec.TrackName, rec.TrackID, rec.LapID, rec.SessionNum, rec.SessionType, rec.SessionName, rec.CarID,
		int32(gearToInt64(rec.Gear)), int32(rec.PlayerCarPosition),
		rec.Speed, rec.LapDistPct, rec.SessionTime, rec.Lat, rec.Lon, rec.LapCurrentLapTime, rec.LapLastLapTime,
		rec.LapDeltaToBestLap, rec.Throttle, rec.Brake, rec.SteeringWheelAngle, rec.RPM, rec.VelocityX, rec.VelocityY,
		rec.VelocityZ, rec.FuelLevel, rec.Alt, rec.LatAccel, rec.LongAccel, rec.VertAccel, rec.Pitch, rec.Roll, rec.Yaw,
		rec.YawNorth, rec.Voltage, rec.WaterTemp, rec.LFpressure, rec.RFpressure, rec.LRpressure, rec.RRpressure,
		rec.LFtempM, rec.RFtempM, rec.LRtempM, rec.RRtempM, rec.Timestamp,
	}
}

// writeBatchPgwire sends the batch as one pipelined pgx.Batch of prepared INSERTs in a transaction.
func (r *Repository) writeBatchPgwire(ctx context.Context, records []*domain.TelemetryPoint) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op after Commit

	// Prepared once per connection (pgx caches by name); Batch.Queue takes no per-query exec mode.
	if _, err := tx.Prepare(ctx, "insert_tick", pgInsert); err != nil {
		return err
	}
	// One pgx.Batch ends in a single Sync, and QuestDB buffers the whole pipeline on heap until it
	// sees it: a 72k-row batch from 4 connections OOM-killed QuestDB's network worker at 4 GB.
	for chunk := range slices.Chunk(records, pgChunkRows) {
		b := &pgx.Batch{}
		for _, rec := range chunk {
			b.Queue("insert_tick", pgArgs(rec)...)
		}
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
