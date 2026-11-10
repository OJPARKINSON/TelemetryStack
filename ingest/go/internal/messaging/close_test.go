package messaging

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OJPARKINSON/IRacing-Display/ingest/go/internal/testfixtures"
)

// queueBatches feeds n batches of 10 ticks; each flush lands in the async publish queue.
func queueBatches(t *testing.T, ps *PubSub, n int) {
	t.Helper()
	ticks := testfixtures.Ticks(n*10, 1)
	for i := 0; i < len(ticks); i += 10 {
		if err := ps.AddStructRecords(ticks[i : i+10]); err != nil {
			t.Fatal(err)
		}
	}
}

// Regression (learnings/upload-bottleneck.md): on a slow link, a normal Close used to give up
// after SHUTDOWN_TIMEOUT, abandon queued batches and still return nil.
func TestClose_SlowLinkDrainsEveryBatch(t *testing.T) {
	var got atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond) // each batch outlasts the shutdown timeout below
		got.Add(1)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.BatchSizeRecords = 10
	cfg.ShutdownTimeout = 50 * time.Millisecond
	ps := newTestPubSub(t, cfg, srv.Client())

	queueBatches(t, ps, 5)
	if err := ps.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if n := got.Load(); n != 5 {
		t.Errorf("server received %d batches, want all 5", n)
	}
}

func TestClose_ReportsFailedBatches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest) // not retryable
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.BatchSizeRecords = 10
	ps := newTestPubSub(t, cfg, srv.Client())

	queueBatches(t, ps, 2)
	if err := ps.Close(); err == nil {
		t.Fatal("Close returned nil after every batch was rejected")
	}
}

// An interrupt still bounds the wait, and the abandoned batches are reported, not swallowed.
func TestCloseContext_InterruptAbandonsAndReports(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select { // never answers on its own
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release) // runs before srv.Close, which waits for handlers

	cfg := testConfig(srv.URL)
	cfg.BatchSizeRecords = 10
	cfg.ShutdownTimeout = 50 * time.Millisecond
	ps := newTestPubSub(t, cfg, srv.Client())

	queueBatches(t, ps, 3)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()
	if err := ps.CloseContext(ctx); err == nil {
		t.Fatal("CloseContext returned nil after abandoning batches")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("interrupted Close took %v, want about SHUTDOWN_TIMEOUT", d)
	}
}

// The final partial batch, flushed by Close, must queue behind the earlier batches rather than
// publish alongside them: one session's batches are never in flight at once, so they arrive in order.
func TestClose_FinalBatchWaitsForQueuedBatches(t *testing.T) {
	var inFlight, maxInFlight atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := inFlight.Add(1)
		for m := maxInFlight.Load(); n > m && !maxInFlight.CompareAndSwap(m, n); m = maxInFlight.Load() {
		}
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.BatchSizeRecords = 10
	ps := newTestPubSub(t, cfg, srv.Client())

	queueBatches(t, ps, 3)
	if err := ps.AddStructRecords(testfixtures.Ticks(5, 1)); err != nil { // stays buffered until Close
		t.Fatal(err)
	}
	if err := ps.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if m := maxInFlight.Load(); m != 1 {
		t.Errorf("max concurrent publishes = %d, want 1", m)
	}
}
