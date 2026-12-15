package tests

// Upload sandbox: the real ingest CLI uploads real .ibt files through toxiproxy to the
// telemetry service + QuestDB, all in containers, sweeping network profiles and CPU/memory
// limits. Opt-in and slow:
//
//	E2E_NETSIM=1 go test ./tests -run TestUploadNetworkProfiles -v -timeout 180m
//	E2E_NETSIM=1 go test ./tests -run TestUploadResourceLimits -v -timeout 180m
//	E2E_NETSIM=1 go test ./tests -run TestUploadProtocols -v -timeout 300m
//
// Env: IBT_DIR (corpus; on macOS Podman it must be under /Users; default ../../ingest/ibt_files),
// SUBSET_FILES (use the N largest files; default 0 = all for the network sweep, 5 for the
// resource sweep), RUNS (repeats per config, median reported; default 3).
// Results feed learnings/upload-bottleneck.md.

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ojparkinson/IRacing-Display/e2e/pkg/containers"
	"github.com/ojparkinson/IRacing-Display/e2e/pkg/verification"
	"github.com/testcontainers/testcontainers-go"
)

type tier struct {
	name             string
	qdb, svc, ingest containers.Resources
	proto            string // empty = inherit the host env
}

// Target host: Raspberry Pi 5, 16 GB (4× Cortex-A76). The sandbox runs on an M4 Pro (14 cores,
// 24 GB) in a 10 vCPU / 17 GiB Podman VM. Memory limits mirror docker-compose.yml; CPU is scaled.
var (
	// A Pi 5's 4×A76 cores ≈ 1.5–2 M4 cores, split between QuestDB and the service.
	piEquiv = tier{"pi-equiv", containers.Resources{CPUs: 1, HeapMB: 4096}, containers.Resources{CPUs: 0.5, MemMB: 1536}, containers.Resources{CPUs: 2}, ""}
	// Pi 5 on paper: 4 cores, 16 GB, ignoring how much slower each core is.
	piNominal = tier{"pi-nominal", containers.Resources{CPUs: 3, HeapMB: 4096}, containers.Resources{CPUs: 1, MemMB: 1536}, containers.Resources{CPUs: 4}, ""}
	// docker-compose.yml limits as written (they assume Pi cores; here they're M4 cores).
	prodCompose = tier{"prod-compose", containers.Resources{CPUs: 4, HeapMB: 4096}, containers.Resources{CPUs: 3, MemMB: 1536}, containers.Resources{CPUs: 3}, ""}
)

// The internet uplink is assumed to be at least 100 Mbit/s; LAN and Wi-Fi cover a home-hosted server.
var netProfiles = []containers.NetProfile{
	{Name: "baseline"},
	{Name: "lan-wired", RTT: time.Millisecond, UpstreamKBps: 125_000},                                         // 1 Gbit/s
	{Name: "wifi", RTT: 4 * time.Millisecond, Jitter: 3 * time.Millisecond, UpstreamKBps: 37_500},             // 300 Mbit/s
	{Name: "fiber-cloud", RTT: 15 * time.Millisecond, Jitter: 3 * time.Millisecond, UpstreamKBps: 62_500},     // 500 Mbit/s up
	{Name: "fiber-cloud-min", RTT: 25 * time.Millisecond, Jitter: 5 * time.Millisecond, UpstreamKBps: 12_500}, // 100 Mbit/s up, the minimum
	// Below the supported minimum. Kept as the end-to-end regression for batches abandoned on a
	// slow drain; `make e2e-netsim` skips it, run it with -run TestUploadNetworkProfiles/slow.
	{Name: "slow-10mbit", RTT: 60 * time.Millisecond, Jitter: 20 * time.Millisecond, UpstreamKBps: 1_250},
}

// resourceCases: the three tiers, then one container varied at a time with the rest at prod-compose.
func resourceCases() []tier {
	cases := []tier{piEquiv, piNominal, prodCompose}
	vary := func(name string, set func(*tier)) {
		c := prodCompose
		c.name = name
		set(&c)
		cases = append(cases, c)
	}
	for _, n := range []float64{1, 2, 4} {
		vary(fmt.Sprintf("qdb-cpu-%g", n), func(c *tier) { c.qdb = containers.Resources{CPUs: n, HeapMB: 4096} })
	}
	for _, h := range []int{1024, 2048, 4096, 8192} {
		vary(fmt.Sprintf("qdb-heap-%dm", h), func(c *tier) { c.qdb = containers.Resources{CPUs: 4, HeapMB: h} })
	}
	for _, n := range []float64{0.5, 1, 2, 3} {
		vary(fmt.Sprintf("svc-cpu-%g", n), func(c *tier) { c.svc = containers.Resources{CPUs: n, MemMB: 1536} })
	}
	// Regression for the service OOM: with the points budget, every size here must survive.
	for _, m := range []int{256, 512, 768, 1536} {
		vary(fmt.Sprintf("svc-mem-%dm", m), func(c *tier) { c.svc = containers.Resources{CPUs: 3, MemMB: m} })
	}
	for _, n := range []float64{1, 2, 4} {
		vary(fmt.Sprintf("ingest-cpu-%g", n), func(c *tier) { c.ingest = containers.Resources{CPUs: n} })
	}
	return cases
}

func TestUploadNetworkProfiles(t *testing.T) {
	sb := newSandbox(t, envInt("SUBSET_FILES", 0))
	st := sb.startStack(t, piEquiv) // shared across profiles; only the link changes
	for _, p := range netProfiles {
		t.Run(p.Name, func(sub *testing.T) {
			if err := sb.proxy.SetProfile(sb.ctx, p); err != nil {
				sub.Fatalf("set profile: %v", err)
			}
			if dead := sb.measure(sub, p.Name, st); dead {
				st = sb.startStack(t, piEquiv) // a dead stack would void every later profile
			}
		})
	}
}

func TestUploadResourceLimits(t *testing.T) {
	sb := newSandbox(t, envInt("SUBSET_FILES", 5))
	if err := sb.proxy.SetProfile(sb.ctx, netProfiles[0]); err != nil {
		t.Fatalf("set profile: %v", err)
	}
	for _, c := range resourceCases() {
		t.Run(c.name, func(t *testing.T) {
			sb.measure(t, c.name, sb.startStack(t, c)) // limits can't change in place: fresh stack per config
		})
	}
}

// protocolCases sizes a 6-core / 12-thread host (Ryzen 7600X): every case stays at ≤10 threads and
// ≤14 GB so other containers on the box (Immich) keep some headroom, except max-qdb6 which
// deliberately uses all 12 threads for short benchmark runs.
func protocolCases() []tier {
	cases := []tier{piEquiv}
	at := func(name string, qdbCPUs, svcCPUs, ingCPUs float64) {
		cases = append(cases, tier{name,
			containers.Resources{CPUs: qdbCPUs, HeapMB: 4096}, containers.Resources{CPUs: svcCPUs, MemMB: 1536}, containers.Resources{CPUs: ingCPUs}, ""})
	}
	for _, n := range []float64{0.5, 1, 2, 4} {
		at(fmt.Sprintf("svc-cpu-%g", n), 4, n, 2)
	}
	for _, n := range []float64{1, 2, 4, 6} {
		at(fmt.Sprintf("qdb-cpu-%g", n), n, 4, 2)
	}
	// The client needs ~2 CPUs at 300k+ rows/s; with 1 it was the bottleneck.
	at("max", 3, 3, 4)
	// Short benchmark runs only: every thread on the 6c/12t 7600X, leaving nothing for Immich.
	// qdb's 3-CPU cap was the ceiling in max; svc idles (6% avg at 0.5 CPU), so it funds qdb.
	at("max-qdb6", 6, 2, 4)
	// Balanced 12-thread split: svc peaked at 93% of 2 CPUs in max-qdb6, while qdb used 4.6 of 6.
	at("max-12", 5, 3, 4)
	if only := os.Getenv("TIERS"); only != "" { // comma-separated tier names, e.g. TIERS=pi-equiv
		cases = slices.DeleteFunc(cases, func(c tier) bool { return !slices.Contains(strings.Split(only, ","), c.name) })
	}
	return cases
}

// TestUploadProtocols compares QuestDB write protocols (ILP v1, ILP v2, QWP, pgwire) across the
// CPU tiers in protocolCases, unthrottled. PROTOCOLS picks a subset (comma-separated).
func TestUploadProtocols(t *testing.T) {
	sb := newSandbox(t, envInt("SUBSET_FILES", 5))
	if err := sb.proxy.SetProfile(sb.ctx, netProfiles[0]); err != nil {
		t.Fatalf("set profile: %v", err)
	}
	protos := strings.Split(cmp.Or(os.Getenv("PROTOCOLS"), "v1,v2,qwp,pgwire"), ",")
	for _, p := range protos {
		t.Run(p, func(t *testing.T) {
			for _, c := range protocolCases() {
				c.proto = p
				t.Run(c.name, func(t *testing.T) {
					sb.measure(t, p+"/"+c.name, sb.startStack(t, c))
				})
			}
		})
	}
}

type sandbox struct {
	ctx    context.Context
	nw     *testcontainers.DockerNetwork
	proxy  *containers.Toxiproxy
	corpus string
	runs   int
	want   int // row count every successful run must land; set by the first one
}

type stack struct {
	tier     tier
	qdb, svc *testcontainers.DockerContainer
}

type result struct {
	ingest   containers.IngestResult
	landed   time.Duration // ingest start → last new row seen in QuestDB
	rows     int
	stats    map[string]containers.Stats
	casualty string // container that was OOM-killed or died, if any
}

func newSandbox(t *testing.T, subset int) *sandbox {
	if os.Getenv("E2E_NETSIM") != "1" {
		t.Skip("set E2E_NETSIM=1 to run the upload sandbox")
	}
	ctx := context.Background()
	nw, err := containers.CreateNetwork(ctx)
	if err != nil {
		t.Fatalf("network: %v", err)
	}
	testcontainers.CleanupNetwork(t, nw)
	return &sandbox{
		ctx:    ctx,
		nw:     nw,
		proxy:  containers.SpinUpToxiProxy(t, ctx, nw),
		corpus: corpusDir(t, subset),
		runs:   max(1, envInt("RUNS", 3)),
	}
}

func (sb *sandbox) startStack(t *testing.T, c tier) *stack {
	qdb := containers.SpinUpQuestDB(t, sb.ctx, sb.nw, containers.QuestDBLimits(c.qdb)...)
	env := map[string]string{"SENDER_POOL_SIZE": "4", "QUEUE_WORKERS": "4", "QUEUE_MAX_POINTS": "400000"} // prod values
	if c.proto != "" {
		env["QUESTDB_PROTOCOL"] = c.proto
	}
	if c.svc.MemMB > 0 {
		env["GOMEMLIMIT"] = fmt.Sprintf("%dMiB", c.svc.MemMB*8/10) // ~80% of the limit, as in prod
	}
	svc := containers.StartTelemetryService(t, sb.ctx, sb.nw, containers.Limits(c.svc), testcontainers.WithEnv(env))
	return &stack{tier: c, qdb: qdb, svc: svc}
}

// measure runs the ingest sb.runs times against st and logs the median run, or the
// failed run if a container died. It reports whether the stack is dead.
func (sb *sandbox) measure(t *testing.T, name string, st *stack) (dead bool) {
	var runs []result
	for i := range sb.runs {
		r := sb.runOnce(t, st, fmt.Sprintf("%s-run%d", name, i+1))
		t.Logf("run %d/%d: %s", i+1, sb.runs, r.row(name))
		runs = append(runs, r)
		if r.casualty != "" {
			dead = true
			break // later runs would only repeat the failure
		}
	}
	report := runs[len(runs)-1]
	if !dead {
		slices.SortFunc(runs, func(a, b result) int { return int(a.landed - b.landed) })
		report = runs[len(runs)/2]
	}
	t.Logf("RESULT %s", report.row(name))

	for _, r := range runs {
		if r.casualty != "" || r.ingest.ExitCode != 0 {
			continue // recorded as a result, not a failure
		}
		if sb.want == 0 {
			sb.want = r.rows
		}
		if r.rows != sb.want {
			t.Errorf("landed %d rows, want %d: a slow or small config must not lose or duplicate data", r.rows, sb.want)
			for _, l := range strings.Split(r.ingest.Logs, "\n") {
				if ll := strings.ToLower(l); strings.Contains(ll, "abandon") || strings.Contains(ll, "fail") || strings.Contains(ll, "timeout") || strings.Contains(ll, "error") {
					t.Log("  ingest: " + l)
				}
			}
		}
	}
	return dead
}

func (sb *sandbox) runOnce(t *testing.T, st *stack, label string) result {
	if err := verification.TunicateTable(); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	ing := containers.StartIngest(t, sb.ctx, sb.nw, sb.corpus, st.tier.ingest)
	start := time.Now()
	profileService(t, sb.ctx, st.svc, label)
	stop := containers.SampleStats(sb.ctx,
		containers.Watch{Name: "qdb", ID: st.qdb.GetContainerID(), CPUs: st.tier.qdb.CPUs},
		containers.Watch{Name: "svc", ID: st.svc.GetContainerID(), CPUs: st.tier.svc.CPUs},
		containers.Watch{Name: "ingest", ID: ing.GetContainerID(), CPUs: st.tier.ingest.CPUs},
	)

	done := make(chan containers.IngestResult, 1)
	go func() {
		r, err := containers.WaitIngest(sb.ctx, ing)
		if err != nil {
			t.Errorf("wait for ingest: %v", err)
		}
		done <- r
	}()

	r := result{}
	var stalled bool
	r.rows, r.landed, r.ingest, stalled = waitLanded(t, start, done)
	r.stats = stop()

	if stalled {
		r.casualty = "stalled" // keeps it out of the median and sb.want, and stops further runs
	}
	if r.ingest.OOMKilled {
		r.casualty = "ingest OOM"
	}
	for _, c := range []struct {
		name string
		ctr  *testcontainers.DockerContainer
	}{{"qdb", st.qdb}, {"svc", st.svc}} {
		if s, err := c.ctr.State(sb.ctx); err == nil && (s.OOMKilled || !s.Running) {
			r.casualty = fmt.Sprintf("%s died (OOM=%v)", c.name, s.OOMKilled)
		}
	}
	if r.ingest.ExitCode != 0 {
		lines := strings.Split(strings.TrimSpace(r.ingest.Logs), "\n")
		t.Logf("ingest exited %d; last lines:\n%s", r.ingest.ExitCode, strings.Join(lines[max(0, len(lines)-5):], "\n"))
	}
	return r
}

// waitLanded polls the row count every 200 ms until ingest has exited and the count has
// been stable for 10s, returning the count and when it last grew. It fails the run if no new
// row lands for 5 min while ingest is still running (a wedged QuestDB stays "running"), and
// reports that as stalled.
func waitLanded(t *testing.T, start time.Time, done <-chan containers.IngestResult) (int, time.Duration, containers.IngestResult, bool) {
	const stableFor, stalledFor = 10 * time.Second, 5 * time.Minute
	var ing containers.IngestResult
	exited := false
	last, lastChange := -1, time.Now()

	tick := time.NewTicker(200 * time.Millisecond) // runs can be a few seconds at 1M rows/s
	defer tick.Stop()
	for {
		select {
		case ing = <-done:
			exited = true
			done = nil
		case <-tick.C:
		}
		n, err := verification.GetRecordCount()
		if err != nil {
			continue // QuestDB busy or briefly unreachable; the stall check bounds this
		}
		if n != last {
			last, lastChange = n, time.Now()
		}
		if exited && time.Since(lastChange) >= stableFor {
			return last, lastChange.Sub(start), ing, false
		}
		if time.Since(lastChange) >= stalledFor {
			t.Errorf("stalled: no new rows for %v (count %d), ingest still running", stalledFor, last)
			return last, lastChange.Sub(start), ing, true
		}
	}
}

func (r result) row(name string) string {
	s := func(k string) string {
		st := r.stats[k]
		return fmt.Sprintf("%s cpu %3.0f%%/%3.0f%% mem %5dMB", k, st.AvgCPU, st.PeakCPU, st.PeakMemMB)
	}
	rate := 0.0
	if r.landed > 0 {
		rate = float64(r.rows) / r.landed.Seconds()
	}
	note := r.casualty
	if r.ingest.ExitCode != 0 {
		note = strings.TrimSpace(note + fmt.Sprintf(" ingest exit %d", r.ingest.ExitCode))
	}
	return fmt.Sprintf("%-16s ingest %7.1fs landed %7.1fs rows %8d %7.0f rows/s | %s | %s | %s %s",
		name, r.ingest.Wall.Seconds(), r.landed.Seconds(), r.rows, rate,
		s("qdb"), s("svc"), s("ingest"), note)
}

// corpusDir returns IBT_DIR (or the repo corpus). With n > 0 it returns a dir of hardlinks to
// the n largest files, kept under e2e/ (same filesystem as the corpus, and mountable by the Podman VM on macOS).
func corpusDir(t *testing.T, n int) string {
	base := os.Getenv("IBT_DIR")
	if base == "" {
		base = filepath.Join("..", "..", "ingest", "ibt_files")
	}
	base, err := filepath.Abs(base)
	if err != nil {
		t.Fatal(err)
	}
	if n <= 0 {
		return base
	}

	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatalf("corpus: %v", err)
	}
	type file struct {
		name string
		size int64
	}
	var files []file
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() && filepath.Ext(e.Name()) == ".ibt" {
			files = append(files, file{e.Name(), info.Size()})
		}
	}
	slices.SortFunc(files, func(a, b file) int {
		if a.size != b.size {
			return int(b.size - a.size)
		}
		return strings.Compare(a.name, b.name)
	})
	files = files[:min(n, len(files))]

	dir, err := filepath.Abs(filepath.Join("..", ".corpus-subset", strconv.Itoa(n)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		dst := filepath.Join(dir, f.name)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if err := os.Link(filepath.Join(base, f.name), dst); err != nil {
			t.Fatalf("link subset file: %v", err)
		}
	}
	return dir
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

// profileService saves a 20s CPU profile of the telemetry service (pprof on :9092) to
// $SVC_PROFILE_DIR/<label>.pprof, in the background, when that env var is set.
func profileService(t *testing.T, ctx context.Context, svc *testcontainers.DockerContainer, label string) {
	dir := os.Getenv("SVC_PROFILE_DIR")
	if dir == "" {
		return
	}
	base, err := svc.PortEndpoint(ctx, "9092/tcp", "http")
	if err != nil {
		t.Logf("profile %s: %v", label, err)
		return
	}
	go func() {
		res, err := http.Get(base + "/debug/pprof/profile?seconds=20")
		if err != nil {
			t.Logf("profile %s: %v", label, err)
			return
		}
		defer res.Body.Close()
		f, err := os.Create(filepath.Join(dir, strings.ReplaceAll(label, "/", "-")+".pprof"))
		if err != nil {
			t.Logf("profile %s: %v", label, err)
			return
		}
		defer f.Close()
		_, _ = io.Copy(f, res.Body)
	}()
}
