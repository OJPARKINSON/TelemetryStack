package messaging

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/OJPARKINSON/ibt"
)

func TestPutUpload(t *testing.T) {
	var got string
	var body uploadBody
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL + "/api/ingest")
	if err := PutUpload(context.Background(), srv.Client(), cfg, "77571117", "a.ibt", UploadGaps, 7); err != nil {
		t.Fatal(err)
	}
	if got != "PUT /api/sessions/77571117/upload" || body != (uploadBody{"a.ibt", "gaps", 7}) {
		t.Fatalf("sent %s %+v", got, body)
	}
}

func TestUniqueRecordsSkipsRepeatedTicks(t *testing.T) {
	cfg := testConfig("http://unused")
	cfg.DryRun = true
	ps := NewPubSub("1", time.Now(), cfg, http.DefaultClient, 0)
	start := time.Date(2025, 6, 7, 12, 0, 0, 0, time.UTC)
	next := start.Add(time.Second / 60)
	if err := ps.AddStructRecords([]*ibt.TelemetryTick{{TickTime: start}, {TickTime: start}}); err != nil {
		t.Fatal(err)
	}
	if err := ps.AddStructRecords([]*ibt.TelemetryTick{{TickTime: next}, {TickTime: next}}); err != nil {
		t.Fatal(err)
	}
	if err := ps.CloseContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m := ps.GetMetrics(); m.TotalRecords != 4 || m.UniqueRecords != 2 {
		t.Fatalf("total %d, unique %d; want 4 and 2", m.TotalRecords, m.UniqueRecords)
	}
}
