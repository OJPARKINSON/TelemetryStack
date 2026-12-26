package questdb

import (
	"testing"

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
