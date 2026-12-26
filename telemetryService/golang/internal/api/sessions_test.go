package api

import (
	"encoding/csv"
	"net/http"
	"testing"

	"github.com/ojparkinson/telemetryService/internal/domain"
)

func TestLapEndpointsFilterBySessionType(t *testing.T) {
	for _, path := range []string{"/laps", "/laps/summary", "/laps/2", "/laps/2.csv", "/laps/2/geojson"} {
		for query, want := range map[string]string{"": "RACE", "?type=QUALIFY": "QUALIFY", "?type=PRACTICE": "PRACTICE"} {
			f := &fakeSessions{}
			serveTracks(f, http.MethodGet, "/api/sessions/1"+path+query, "")
			if f.asked != want {
				t.Errorf("%s%s asked for %q, want %q", path, query, f.asked, want)
			}
		}

		f := &fakeSessions{}
		if rec := serveTracks(f, http.MethodGet, "/api/sessions/1"+path+"?type=nope", ""); rec.Code != http.StatusBadRequest || f.asked != "" {
			t.Errorf("%s?type=nope: status %d, asked %q; want 400 and no query", path, rec.Code, f.asked)
		}
	}
}

func TestLapCSV(t *testing.T) {
	f := &fakeSessions{points: []domain.TelemetryPoint{{SessionTime: 10.5, LapDistPct: 0.25, Speed: 70, Gear: 6}}}
	rec := serveTracks(f, http.MethodGet, "/api/sessions/1/laps/12.csv", "")
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil || rec.Code != http.StatusOK || f.askedLap != "12" {
		t.Fatalf("status %d, lap %q, err %v", rec.Code, f.askedLap, err)
	}
	if len(rows) != 2 || rows[0][3] != "speed" || rows[1][3] != "70" || rows[0][5] != "gear" || rows[1][5] != "6" {
		t.Fatalf("rows = %v", rows)
	}

	if rec := serveTracks(&fakeSessions{}, http.MethodGet, "/api/sessions/1/laps/99.csv", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing lap: status %d, want 404", rec.Code)
	}
}
