package queue

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ojparkinson/telemetryService/internal/domain"
	"golang.org/x/sync/semaphore"
)

// stalledWriter stands in for a slow QuestDB: every write waits until release is closed.
type stalledWriter struct {
	release chan struct{}
	wrote   atomic.Int64
}

func (w *stalledWriter) WriteBatch(_ context.Context, records []*domain.TelemetryPoint) error {
	<-w.release
	w.wrote.Add(int64(len(records)))
	return nil
}

func points(n int) []*domain.TelemetryPoint {
	ps := make([]*domain.TelemetryPoint, n)
	for i := range ps {
		ps[i] = &domain.TelemetryPoint{Timestamp: time.Unix(int64(i), 0)}
	}
	return ps
}

func startQueue(t *testing.T, w domain.TelemetryWriter, maxPoints int64) *Queue {
	t.Helper()
	q := NewQueue(w)
	q.maxPoints = maxPoints
	q.budget = semaphore.NewWeighted(maxPoints)
	q.admitWait = 50 * time.Millisecond
	q.StartRouter()
	for i := range q.Workers {
		q.StartWorker(i)
	}
	return q
}

// Regression (learnings/upload-bottleneck.md): buffered points used to be bounded only by
// batch count, so a slow writer let memory grow until the container was OOM-killed.
func TestWriteBatch_PointsBudgetRejectsWhenFull(t *testing.T) {
	w := &stalledWriter{release: make(chan struct{})}
	q := startQueue(t, w, 10)

	if err := q.WriteBatch(context.Background(), points(10)); err != nil {
		t.Fatalf("first batch fits the budget: %v", err)
	}
	if err := q.WriteBatch(context.Background(), points(5)); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("over budget: err = %v, want ErrQueueFull (→ 429)", err)
	}

	close(w.release) // the writer catches up and frees the budget
	if err := q.WriteBatch(context.Background(), points(5)); err != nil {
		t.Fatalf("after the writer drained: %v", err)
	}
	q.Shutdown()
	if got := w.wrote.Load(); got != 15 {
		t.Errorf("wrote %d points, want 15 (rejected batch excluded)", got)
	}
}

// A batch bigger than the whole budget takes all of it instead of waiting forever.
func TestWriteBatch_OversizedBatchIsAdmitted(t *testing.T) {
	w := &stalledWriter{release: make(chan struct{})}
	close(w.release)
	q := startQueue(t, w, 10)

	if err := q.WriteBatch(context.Background(), points(25)); err != nil {
		t.Fatalf("oversized batch: %v", err)
	}
	if err := q.WriteBatch(context.Background(), points(25)); err != nil {
		t.Fatalf("second oversized batch, after the first released its budget: %v", err)
	}
	q.Shutdown()
	if got := w.wrote.Load(); got != 50 {
		t.Errorf("wrote %d points, want 50", got)
	}
}
