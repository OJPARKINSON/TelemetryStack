package queue

import (
	"context"
	"log"
	"os"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ojparkinson/telemetryService/internal/domain"
	"github.com/ojparkinson/telemetryService/internal/metrics"
	"golang.org/x/sync/semaphore"
)

var ErrQueueFull = domain.ErrQueueFull

const dayNanos = int64(24 * time.Hour)

type Queue struct {
	routerCh chan []*domain.TelemetryPoint
	workerCh []chan []*domain.TelemetryPoint
	writer   domain.TelemetryWriter
	routerWg sync.WaitGroup
	workerWg sync.WaitGroup
	Workers  int
	maxMerge int

	// budget caps points held between WriteBatch and the QuestDB write, so memory is bounded
	// by points rather than batch count (learnings/upload-bottleneck.md).
	budget    *semaphore.Weighted
	maxPoints int64
	admitWait time.Duration // how long WriteBatch waits for budget before ErrQueueFull (→ 429)
}

// WorkerCount is QUEUE_WORKERS, or GOMAXPROCS (at least 2) when unset.
func WorkerCount() int {
	if n, err := strconv.Atoi(os.Getenv("QUEUE_WORKERS")); err == nil && n > 0 {
		return n
	}
	return max(runtime.GOMAXPROCS(0), 2)
}

func NewQueue(writer domain.TelemetryWriter) *Queue {
	workers := WorkerCount()

	maxMerge := 100_000
	if b := os.Getenv("QUEUE_MAX_MERGE"); b != "" {
		if n, err := strconv.Atoi(b); err == nil && n > 0 {
			maxMerge = n
		}
	}
	maxPoints := int64(400_000) // ~200 MB of points at the ~500 B/point measured in the e2e sandbox
	if v := os.Getenv("QUEUE_MAX_POINTS"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			maxPoints = n
		}
	}
	bufSize := workers * 8

	queue := &Queue{
		routerCh: make(chan []*domain.TelemetryPoint, bufSize),
		workerCh: make([]chan []*domain.TelemetryPoint, workers),
		writer:   writer,
		routerWg: sync.WaitGroup{},
		workerWg: sync.WaitGroup{},
		Workers:  workers,
		maxMerge: maxMerge,

		budget:    semaphore.NewWeighted(maxPoints),
		maxPoints: maxPoints,
		admitWait: 10 * time.Second, // well under the ingest client's 30s request timeout
	}

	for i := range queue.workerCh {
		queue.workerCh[i] = make(chan []*domain.TelemetryPoint, 8)
	}

	return queue
}

func dayIndex(timestamp time.Time) int64 {
	return timestamp.UTC().UnixNano() / dayNanos
}

func (q *Queue) routeFor(batch []*domain.TelemetryPoint) int {
	day := dayIndex(batch[0].Timestamp)
	worker := day % int64(q.Workers)
	if worker < 0 {
		worker += int64(q.Workers)
	}

	return int(worker)
}

func (q *Queue) StartRouter() {
	q.routerWg.Add(1)
	go func() {
		defer q.routerWg.Done()
		for batch := range q.routerCh {
			if len(batch) == 0 {
				continue
			}
			worker := q.routeFor(batch)
			q.workerCh[worker] <- batch
			metrics.QueueDepth.Set(float64(len(q.routerCh)))
		}

		for _, workerCh := range q.workerCh {
			close(workerCh)
		}
	}()
}

func (q *Queue) StartWorker(id int) {
	q.workerWg.Add(1)
	go func() {
		defer q.workerWg.Done()
		for batch := range q.workerCh[id] {
			merged := batch
			held := q.weight(batch)
			coalesced := 0
			for len(merged) < q.maxMerge {
				select {
				case extra, ok := <-q.workerCh[id]:
					if !ok {
						goto flush
					}
					merged = append(merged, extra...)
					held += q.weight(extra)
					coalesced++
				default:
					goto flush
				}
			}
		flush:
			sort.Slice(merged, func(a, b int) bool {
				return merged[a].Timestamp.Before(merged[b].Timestamp)
			})
			metrics.QueueBatchesFlushed.Inc()

			if coalesced > 0 {
				metrics.QueueCoalescedBatches.Add(float64(coalesced))
			}
			if err := q.writer.WriteBatch(context.Background(), merged); err != nil {
				log.Printf("queue worker %d: write failed (%d points): %v", id, len(merged), err)
			}
			q.budget.Release(held)
		}
	}()
}

// weight is a batch's share of the budget; a batch bigger than the whole budget takes all of it.
func (q *Queue) weight(batch []*domain.TelemetryPoint) int64 {
	return min(int64(len(batch)), q.maxPoints)
}

// WriteBatch queues records once the points budget has room, waiting up to admitWait.
// It returns ErrQueueFull (the handler answers 429, which the ingest retries) rather than
// letting buffered points grow until the container is OOM-killed.
func (q *Queue) WriteBatch(ctx context.Context, records []*domain.TelemetryPoint) error {
	start := time.Now()
	n := q.weight(records)

	admitCtx, cancel := context.WithTimeout(ctx, q.admitWait)
	defer cancel()
	if err := q.budget.Acquire(admitCtx, n); err != nil {
		return ErrQueueFull
	}

	select {
	case q.routerCh <- records:
		metrics.QueueEnqueueDuration.Observe(time.Since(start).Seconds())
		metrics.QueueDepth.Set(float64(len(q.routerCh)))
		return nil
	case <-ctx.Done():
		q.budget.Release(n)
		return ErrQueueFull
	}
}

func (q *Queue) Shutdown() {
	close(q.routerCh)
	q.routerWg.Wait()
	q.workerWg.Wait()
	log.Println("Ingest queue drained and stopped")
}
