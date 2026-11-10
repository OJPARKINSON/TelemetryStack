package containers

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/testcontainers/testcontainers-go"
)

// Resources caps one container. Zero values mean no limit.
type Resources struct {
	CPUs   float64
	MemMB  int // container memory limit (QuestDB derives it from HeapMB)
	HeapMB int // QuestDB JVM heap
}

func (r Resources) apply(hc *container.HostConfig) {
	if r.CPUs > 0 {
		hc.NanoCPUs = int64(r.CPUs * 1e9)
	}
	if r.MemMB > 0 {
		hc.Memory = int64(r.MemMB) << 20
	}
}

// Limits caps CPU and memory on any container started by these helpers.
func Limits(r Resources) testcontainers.CustomizeRequestOption {
	return testcontainers.WithHostConfigModifier(r.apply)
}

// QuestDBLimits sizes QuestDB's container, JVM heap and worker count from r.
func QuestDBLimits(r Resources) []testcontainers.ContainerCustomizer {
	// QuestDB lives mostly off-heap (mmap + page cache), so a heap-sized limit just gets OOM-killed.
	r.MemMB = r.HeapMB + 1536
	return []testcontainers.ContainerCustomizer{
		Limits(r),
		testcontainers.WithEnv(map[string]string{
			"JAVA_OPTS":                      fmt.Sprintf("-Xms%[1]dm -Xmx%[1]dm -XX:+UseG1GC", r.HeapMB),
			"QDB_SHARED_WORKER_COUNT":        strconv.Itoa(max(1, int(r.CPUs))),
			"QDB_CAIRO_MAX_UNCOMMITTED_ROWS": "300000", // prod value (docker-compose.yml)
		}),
	}
}

// Watch names a running container to sample, with its CPU cap (0 = uncapped).
type Watch struct {
	Name string
	ID   string
	CPUs float64
}

// Stats is CPU as a % of the container's own cap (of one core when uncapped) and peak memory.
type Stats struct {
	AvgCPU, PeakCPU float64
	PeakMemMB       int
}

// SampleStats polls each container once a second; the returned stop func ends sampling.
func SampleStats(ctx context.Context, watches ...Watch) (stop func() map[string]Stats) {
	provider, err := testcontainers.NewDockerProvider()
	if err != nil {
		return func() map[string]Stats { return nil }
	}
	cli := provider.Client()
	ctx, cancel := context.WithCancel(ctx)

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = map[string]Stats{}
	)
	for _, w := range watches {
		wg.Go(func() {
			capCPUs := w.CPUs
			if capCPUs <= 0 {
				capCPUs = 1
			}
			var sum float64
			var n int
			var st Stats
			var prevCPU uint64
			var prevAt time.Time

			tick := time.NewTicker(time.Second)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					if n > 0 {
						st.AvgCPU = sum / float64(n)
					}
					mu.Lock()
					out[w.Name] = st
					mu.Unlock()
					return
				case <-tick.C:
				}
				r, err := cli.ContainerStats(ctx, w.ID, false)
				if err != nil {
					continue // container gone or ctx cancelled
				}
				var s container.StatsResponse
				err = json.NewDecoder(r.Body).Decode(&s)
				r.Body.Close()
				if err != nil {
					continue
				}
				now, cpu := time.Now(), s.CPUStats.CPUUsage.TotalUsage
				if !prevAt.IsZero() && cpu >= prevCPU {
					pct := float64(cpu-prevCPU) / float64(now.Sub(prevAt).Nanoseconds()) / capCPUs * 100
					sum += pct
					n++
					st.PeakCPU = max(st.PeakCPU, pct)
				}
				prevCPU, prevAt = cpu, now
				st.PeakMemMB = max(st.PeakMemMB, int(s.MemoryStats.Usage>>20))
			}
		})
	}
	return func() map[string]Stats {
		cancel()
		wg.Wait()
		provider.Close()
		return out
	}
}
