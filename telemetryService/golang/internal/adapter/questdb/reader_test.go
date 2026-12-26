package questdb

import (
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/ojparkinson/telemetryService/internal/db/generated"
)

func TestLapSummariesTakeTheTimeFromTheNextLap(t *testing.T) {
	laps := lapSummariesFromRows([]generated.ListLapSummariesRow{
		{LapID: 1, PrevLapTime: -1, EndDistPct: 0.999},
		{LapID: 2, PrevLapTime: 239.85, EndDistPct: 0.999},
		{LapID: 3, PrevLapTime: -1, EndDistPct: 0.999}, // lap 2 had no official time
		{LapID: 5, PrevLapTime: 240, EndDistPct: 0.1},  // lap 4 is missing, so 240 isn't lap 3's
	})

	if laps[0].LapTime == nil || *laps[0].LapTime != 239.85 {
		t.Errorf("lap 1 time = %v, want 239.85", laps[0].LapTime)
	}
	for _, i := range []int{1, 2, 3} {
		if laps[i].LapTime != nil {
			t.Errorf("lap %d time = %v, want none", laps[i].LapID, *laps[i].LapTime)
		}
	}
	if !laps[2].Complete || laps[3].Complete {
		t.Errorf("complete = %v, %v; want true, false", laps[2].Complete, laps[3].Complete)
	}
}

func TestUploadStates(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	row := func(id, state string, ticks int64, age time.Duration) generated.ListUploadsRow {
		return generated.ListUploadsRow{
			SessionID: pgtype.Text{String: id},
			State:     pgtype.Text{String: state},
			Ticks:     pgtype.Int8{Int64: ticks},
			UpdatedAt: pgtype.Timestamp{Time: now.Add(-age)},
		}
	}
	got := uploadStates([]generated.ListUploadsRow{
		row("worst file wins", "gaps", 0, 0), row("worst file wins", "complete", 5, 0),
		row("still sending", "complete", 5, 0), row("still sending", "processing", 0, 0),
		row("all stored", "complete", 4, time.Hour), row("all stored", "complete", 6, time.Hour),
		row("same file twice", "complete", 10, time.Hour), row("same file twice", "complete", 10, time.Hour),
		row("settling", "complete", 11, time.Second),
		row("lost ticks", "complete", 11, time.Hour),
		row("crashed", "processing", 0, 2*time.Hour),
	}, map[string]int64{"worst file wins": 5, "still sending": 5, "all stored": 10, "same file twice": 10, "settling": 10, "lost ticks": 10}, now)
	want := map[string]string{
		"worst file wins": "gaps", "still sending": "processing", "all stored": "complete",
		"same file twice": "complete", "settling": "processing", "lost ticks": "gaps", "crashed": "gaps",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
