package api

import (
	"net/http"
	"testing"
)

func TestLapEndpointsFilterBySessionType(t *testing.T) {
	for _, path := range []string{"/laps", "/laps/summary", "/laps/2", "/laps/2/geojson"} {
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
