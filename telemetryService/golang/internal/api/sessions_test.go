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

func TestPutUpload(t *testing.T) {
	cases := []struct {
		name, id, body string
		status         int
	}{
		{"valid", "77571117", `{"file":"a.ibt","state":"complete"}`, http.StatusNoContent},
		{"non-digit id", "abc", `{"file":"a.ibt","state":"complete"}`, http.StatusBadRequest},
		{"no file", "77571117", `{"state":"complete"}`, http.StatusBadRequest},
		{"unknown state", "77571117", `{"file":"a.ibt","state":"done"}`, http.StatusBadRequest},
		{"bad json", "77571117", `{`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeSessions{}
			rec := serveTracks(f, http.MethodPut, "/api/sessions/"+tc.id+"/upload", tc.body)
			if rec.Code != tc.status || (len(f.uploads) == 1) != (tc.status == http.StatusNoContent) {
				t.Fatalf("status = %d, stored = %v; want %d", rec.Code, f.uploads, tc.status)
			}
		})
	}
}
