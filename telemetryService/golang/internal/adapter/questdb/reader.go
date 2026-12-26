package questdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/ojparkinson/telemetryService/internal/db/generated"
	"github.com/ojparkinson/telemetryService/internal/domain"
	"github.com/ojparkinson/telemetryService/internal/metrics"
)

func observeQuery(operation string, start time.Time, err error) {
	metrics.QuestDBQueryDuration.WithLabelValues(operation).Observe(time.Since(start).Seconds())
	if err != nil {
		metrics.QuestDBQueryErrors.WithLabelValues(operation).Inc()
	}
}

func (r *Repository) ListSessions(ctx context.Context) (_ []domain.Session, err error) {
	start := time.Now()
	defer func() { observeQuery("list_sessions", start, err) }()

	rows, err := r.queries.ListSessions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	uploads, err := r.queries.ListUploads(ctx)
	if err != nil {
		return nil, fmt.Errorf("list uploads: %w", err)
	}
	counts, err := r.queries.CountTicks(ctx)
	if err != nil {
		return nil, fmt.Errorf("count ticks: %w", err)
	}
	stored := make(map[string]int64, len(counts))
	for _, c := range counts {
		stored[c.SessionID.String] = c.Ticks
	}
	states := uploadStates(uploads, stored, time.Now())

	sessions := make([]domain.Session, len(rows))
	for i, row := range rows {

		var lastUpdated time.Time
		if v, ok := row.LastUpdated.(time.Time); ok {
			lastUpdated = v
		} else if v, ok := row.LastUpdated.(pgtype.Timestamp); ok && v.Valid {
			lastUpdated = v.Time
		}

		sessions[i] = domain.Session{
			SessionID:   row.SessionID.String,
			TrackName:   row.TrackName.String,
			SessionName: row.SessionName.String,
			LapCount:    int(row.LapCount),
			LastUpdated: lastUpdated,
			UploadState: states[row.SessionID.String],
		}
	}
	return sessions, nil
}

// The service accepts batches before it writes them, so a finished upload can trail in for a while.
const uploadSettleTime = 2 * time.Minute

// An ingest that crashed never reports back, so "processing" older than this counts as gaps.
// shortcut: the ingest only reports at the start and end, so a slower upload shows gaps until it finishes.
const uploadStallTime = time.Hour

// uploadStates folds each session's files into its worst state: gaps, then processing, then complete.
// A finished session with fewer ticks stored than sent is processing at first, and gaps after uploadSettleTime.
func uploadStates(uploads []generated.ListUploadsRow, stored map[string]int64, now time.Time) map[string]string {
	rank := map[string]int{domain.UploadComplete: 1, domain.UploadProcessing: 2, domain.UploadGaps: 3}
	states := make(map[string]string, len(uploads))
	sent := make(map[string]int64, len(uploads))
	latest := make(map[string]time.Time, len(uploads))
	// A copy of a file ("name 2.ibt") sends the same ticks again, and they are stored once.
	counted := make(map[generated.ListUploadsRow]bool, len(uploads))
	for _, u := range uploads {
		id, state := u.SessionID.String, u.State.String
		if state == domain.UploadProcessing && now.Sub(u.UpdatedAt.Time) > uploadStallTime {
			state = domain.UploadGaps
		}
		if rank[state] > rank[states[id]] {
			states[id] = state
		}
		if key := (generated.ListUploadsRow{SessionID: u.SessionID, Ticks: u.Ticks}); !counted[key] {
			counted[key] = true
			sent[id] += u.Ticks.Int64
		}
		if u.UpdatedAt.Time.After(latest[id]) {
			latest[id] = u.UpdatedAt.Time
		}
	}
	for id, state := range states {
		if state != domain.UploadComplete || stored[id] >= sent[id] {
			continue
		}
		states[id] = domain.UploadGaps
		if now.Sub(latest[id]) < uploadSettleTime {
			states[id] = domain.UploadProcessing
		}
	}
	return states
}

func (r *Repository) UpsertUpload(ctx context.Context, sessionID, file, state string, ticks int64) (err error) {
	start := time.Now()
	defer func() { observeQuery("upsert_upload", start, err) }()

	err = r.queries.UpsertUpload(ctx, generated.UpsertUploadParams{
		SessionID: pgtype.Text{String: sessionID, Valid: true},
		File:      pgtype.Text{String: file, Valid: true},
		State:     pgtype.Text{String: state, Valid: true},
		Ticks:     pgtype.Int8{Int64: ticks, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("upsert upload: %w", err)
	}
	return nil
}

func (r *Repository) ListLaps(ctx context.Context, sessionID, sessionName string) (_ []domain.Lap, err error) {
	start := time.Now()
	defer func() { observeQuery("list_laps", start, err) }()

	rows, err := r.queries.ListLaps(ctx, generated.ListLapsParams{
		SessionID:   pgtype.Text{String: sessionID, Valid: true},
		SessionName: pgtype.Text{String: sessionName, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list laps: %w", err)
	}

	laps := make([]domain.Lap, len(rows))
	for i, row := range rows {
		laps[i] = domain.Lap{LapID: int(row)}
	}
	return laps, nil
}

func (r *Repository) ListLapSummaries(ctx context.Context, sessionID, sessionName string) (_ []domain.LapSummary, err error) {
	start := time.Now()
	defer func() { observeQuery("list_lap_summaries", start, err) }()

	rows, err := r.queries.ListLapSummaries(ctx, generated.ListLapSummariesParams{
		SessionID:   pgtype.Text{String: sessionID, Valid: true},
		SessionName: pgtype.Text{String: sessionName, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list lap summaries: %w", err)
	}
	return lapSummariesFromRows(rows), nil
}

func lapSummariesFromRows(rows []generated.ListLapSummariesRow) []domain.LapSummary {
	laps := make([]domain.LapSummary, len(rows))
	for i, row := range rows {
		laps[i] = domain.LapSummary{
			LapID:    int(row.LapID),
			FuelUsed: row.FuelStart - row.FuelEnd,
			MaxSpeed: row.MaxSpeed,
			AvgSpeed: row.AvgSpeed,
			Complete: row.EndDistPct > 0.98,
		}
		// iRacing publishes a lap's official time during the next lap, and -1 when it has none.
		if i+1 < len(rows) && rows[i+1].LapID == row.LapID+1 && rows[i+1].PrevLapTime > 0 && laps[i].Complete {
			laps[i].LapTime = &rows[i+1].PrevLapTime
		}
	}
	return laps
}

func (r *Repository) GetLapTelemetry(ctx context.Context, sessionID, lapID, sessionName string) (_ []domain.TelemetryPoint, err error) {
	start := time.Now()
	defer func() { observeQuery("get_lap_telemetry", start, err) }()

	lapIDInt, err := strconv.ParseInt(lapID, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("invalid lap_id: %w", err)
	}
	rows, err := r.queries.GetLapTelemetry(ctx, generated.GetLapTelemetryParams{
		SessionID:   pgtype.Text{String: sessionID, Valid: true},
		LapID:       pgtype.Int4{Int32: int32(lapIDInt), Valid: true},
		SessionName: pgtype.Text{String: sessionName, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("get lap telemetry: %w", err)
	}

	points := make([]domain.TelemetryPoint, len(rows))
	for i, row := range rows {
		points[i] = telemetryPointFromRow(row)
	}
	return points, nil
}

func telemetryPointFromRow(row generated.GetLapTelemetryRow) domain.TelemetryPoint {
	return domain.TelemetryPoint{
		Speed:              row.Speed.Float64,
		Throttle:           row.Throttle.Float64,
		Brake:              row.Brake.Float64,
		RPM:                row.Rpm.Float64,
		Gear:               uint32(row.Gear.Int32),
		LapDistPct:         row.LapDistPct.Float64,
		SteeringWheelAngle: row.SteeringWheelAngle.Float64,
		Lat:                row.Lat.Float64,
		Lon:                row.Lon.Float64,
		VelocityX:          row.VelocityX.Float64,
		VelocityY:          row.VelocityY.Float64,
		VelocityZ:          row.VelocityZ.Float64,
		LatAccel:           row.LatAccel.Float64,
		FuelLevel:          row.FuelLevel.Float64,
		LapCurrentLapTime:  row.LapCurrentLapTime.Float64,
		PlayerCarPosition:  float64(row.PlayerCarPosition.Int32),
		TrackName:          row.TrackName.String,
		SessionNum:         row.SessionNum.String,
		SessionTime:        row.SessionTime.Float64,
	}
}

func (r *Repository) UpsertTrack(ctx context.Context, track domain.Track) (err error) {
	start := time.Now()
	defer func() { observeQuery("upsert_track", start, err) }()

	sectors, err := json.Marshal(track.SectorStartPct)
	if err != nil {
		return fmt.Errorf("marshal sectors: %w", err)
	}
	err = r.queries.UpsertTrack(ctx, generated.UpsertTrackParams{
		TrackID:        pgtype.Text{String: track.TrackID, Valid: true},
		TrackName:      pgtype.Text{String: track.TrackName, Valid: true},
		SectorStartPct: pgtype.Text{String: string(sectors), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("upsert track: %w", err)
	}
	return nil
}

func (r *Repository) GetTrack(ctx context.Context, trackID string) (_ domain.Track, err error) {
	start := time.Now()
	defer func() { observeQuery("get_track", start, err) }()

	row, err := r.queries.GetTrack(ctx, pgtype.Text{String: trackID, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Track{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Track{}, fmt.Errorf("get track: %w", err)
	}

	track := domain.Track{TrackID: row.TrackID.String, TrackName: row.TrackName.String}
	if err := json.Unmarshal([]byte(row.SectorStartPct.String), &track.SectorStartPct); err != nil {
		return domain.Track{}, fmt.Errorf("unmarshal sectors: %w", err)
	}
	return track, nil
}

func (r *Repository) GetLapTrackID(ctx context.Context, sessionID, lapID string) (_ string, err error) {
	start := time.Now()
	defer func() { observeQuery("get_lap_track_id", start, err) }()

	lapIDInt, err := strconv.ParseInt(lapID, 10, 32)
	if err != nil {
		return "", fmt.Errorf("invalid lap_id: %w", err)
	}
	trackID, err := r.queries.GetLapTrackID(ctx, generated.GetLapTrackIDParams{
		SessionID: pgtype.Text{String: sessionID, Valid: true},
		LapID:     pgtype.Int4{Int32: int32(lapIDInt), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get lap track id: %w", err)
	}
	return trackID.String, nil
}
