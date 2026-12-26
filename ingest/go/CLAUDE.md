# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

The Go ingest CLI of the IRacing-Display monorepo (repo root is two levels up at
`../../`). It reads iRacing `.ibt` telemetry files from a local directory, parses
the binary tick buffers into structs, batches them, and POSTs protobuf to the
telemetry service's `/api/ingest`. Everything is one-shot batch processing: scan
the directory, process every file, exit. There is no daemon and no message queue
(RabbitMQ was removed).

## Build, run, test

```bash
go build -o ingest ./cmd/ingest
go run ./cmd/ingest --telemetryPath /path/to/ibt/files    # -p also works; -v for debug logs
```

**Two things will bite you when running:**

1. `process.go` calls `godotenv.Load()` and `log.Fatal`s if `.env` is missing, so
   the binary **must be invoked with `ingest/go/` as the working directory**.
2. The root command takes `--telemetryPath` as a *required flag*. Positional args
   are accepted (`cobra.ArbitraryArgs`) but ignored. Older docs — including the
   repo-root README — show `go run ./cmd/ingest go /path/...`; that form fails.

Tests and benchmarks (from `ingest/go/`):

```bash
make test-ingest   # this module's own suite: go test ./internal/... -race
make test          # NOTE: runs `cd ibt && go test -race ./...` — the parser fork, not this module
make bench         # ibt benchmarks, 3s each
make coverage      # ibt coverage report
WIRE_CODECS=1 go test ./internal/processing -run TestWireCodecs -v  # corpus codec measurement (~25s, opt-in)
go test -run TestWireSize_TicksVsFile -v ./internal/processing/   # single test
IBT_DIR=/path/to/ibt_files go test -run TestWireSize -v ./internal/processing/
```

`TestWireSize_TicksVsFile` needs real `.ibt` files. It looks in `$IBT_DIR`, falling
back to `../../../ibt_files` (repo-root-adjacent, gitignored), and **skips silently**
when neither exists — a "pass" here may mean nothing ran.

The `Makefile` test/bench/coverage targets all `cd ibt` first, so they exercise the
parser fork and **not** `internal/`; `make test-ingest` is the one that runs this
module's suite. `TestWireCodecs` walks the whole corpus, exceeds the 10m timeout
under `-race`, and is therefore gated behind `WIRE_CODECS=1` — it is a measurement,
not a correctness test, and stays out of the default suite.

## Two Go modules

`ibt/` is a **git submodule** (`github.com/OJPARKINSON/ibt`) with its own `go.mod`,
so `go build ./...` from `ingest/go/` does **not** compile it. Production code
imports the published `github.com/OJPARKINSON/ibt v0.1.5` from the module cache.
`go.mod` has a commented-out `replace` directive — uncomment it to develop against
the local checkout. The submodule is currently checked out a few commits behind the
tag in `go.mod`, so edits under `ibt/` have no effect on the built binary until you
both uncomment the replace and re-run.

## Data flow

```
.ibt files
  → processing.Directory.WatchDir()      skip files modified within FILE_AGE_THRESHOLD
  → sorted by filename timestamp, queued as worker.WorkItem
  → worker.WorkerPool (WORKER_COUNT goroutines, errgroup)
  → processing.FileProcessor.ProcessFile
      → ibt.ParseStubs() → stubs.Group() (group by SubSessionID)
      → one messaging.PubSub + one processing.loaderProcessor per group
      → ibt.Process() drives DirectStructParser tick-by-tick
  → loaderProcessor.ProcessStruct   buffers *TelemetryTick into cache
  → PubSub.AddStructRecords         tick struct → protobuf Telemetry
  → PubSub.flushBatchInternal       proto.Marshal → zstd-compress (WIRE_COMPRESSION)
  → POST INGEST_URL (default SERVER_URL:8010/api/ingest),
    content-type application/x-protobuf, content-encoding zstd
```

The whitelist of parsed channels is derived by reflection from the `ibt:"..."` tags
on the anonymous struct returned by `loaderProcessor.Fields()`
(`internal/processing/processor.go`). **That struct is the single source of truth for
which telemetry channels get read off disk** — adding a field to the protobuf without
adding it there yields zeros. `ibt.buildWhitelist` also drops any tag not present in
the file's `VarHeader`, so a typo'd tag fails silently.

### Batching and flush

Two independent batch layers, both driven by `BATCH_SIZE_RECORDS` / `BATCH_SIZE_BYTES`:
`loaderProcessor.cache` (ticks) and `PubSub.recordBatch` (protobuf records). The
loader's byte check uses a hardcoded `estimatedSize := 512` per tick, not a real size.

`flushBatchInternal` hands batches to a publish worker (queue capacity 20). If the
queue is full, the parser **blocks** until space frees up or shutdown — blocking is
the backpressure contract; there is no send-timeout fallback, so one session's
batches stay in order. QuestDB dedups on `(timestamp, session_id)` regardless.

`doPublish` is an HTTP retry loop: transport errors, 429 and 5xx retry
(`MAX_RETRIES + 1` attempts, `RETRY_DELAY` doubling each time, backoff cancels on
shutdown); any other 4xx fails fast. On exhaustion the batch is recorded as failed
and the error propagates — failures are loud, not silent.

## Known data quirks and stale abstractions

- **Wire timestamps come from the disk header.** `AddStructRecords` stamps
  `tick.TickTime` (`DiskHeader.StartDate + SessionTime`), falling back to the
  filename epoch (`FileProcessor.parseFileName`, local time read as UTC) only when the
  header has no start date. Before 2026-10-03 the filename was always used (+1h skew on
  BST files), so data ingested before then needs a truncate + re-ingest; see
  `learnings/ordered-ingest.md` §Prerequisite. A file whose name lacks the date pattern
  is still skipped entirely.
- **Offline (`Test`) sessions report `WeekendInfo.SubSessionID == 0`**, so they all
  collapse into a single wire `session_id`. 16 of 38 files in the local corpus.
- **No mmap.** Despite the name `DirectStructParser.mmapData` and the
  `BenchmarkMmapReader*` test names, `ibt.IbtReader` is a plain `os.ReadFile` into a
  `[]byte`. Zero-copy applies to slicing that buffer, not to the file read. Peak RSS is
  therefore roughly the size of the largest `.ibt` file times the worker count.
- **Dead code**, kept because it is threaded through signatures:
  `messaging.TransformStructBatch` (used only by tests and the wire benchmark).
- `config.Config.DataDirectory` is declared but never populated from `DATA_DIRECTORY`.
- Output: by default `internal/ui` shows a bubbletea progress view (plain lines when
  stdout is not a TTY) fed by `processing.ProgressCallback`, and `log.Printf` is sent to
  `io.Discard`. `-v/--verbose` restores the full zap + std logs and disables the view.
  The progress % counts records the server has accepted (`PubSub.OnPublished`, fired
  from `doPublish` on 2xx) against the disk header's `RecordCount`.

## Config (env vars, via `.env` + `internal/config`)

`WORKER_COUNT` (GOMAXPROCS), `FILE_QUEUE_SIZE` (1000),
`FILE_AGE_THRESHOLD` (30s), `BATCH_SIZE_BYTES` (32MB),
`BATCH_SIZE_RECORDS` (24000), `BATCH_TIMEOUT` (50ms), `MAX_RETRIES` (3),
`RETRY_DELAY` (250ms), `GOMAXPROCS`, `DRY_RUN` (false), `SERVER_URL`
(`http://localhost`), `INGEST_URL` (overrides the full ingest endpoint),
`WIRE_COMPRESSION` (`zstd`; `none` is the kill-switch, unrecognised values degrade
to `none`), `SHUTDOWN_TIMEOUT` (30s, bounds the final publish drain).

`SERVER_URL` is a bare scheme+host: the publisher posts to
`INGEST_URL`, default `SERVER_URL+":8010/api/ingest"`, and the metrics pusher
appends `:9091` (Prometheus pushgateway, started unless `DRY_RUN`).
`MEM_PROFILE=/path/heap.out` writes a heap profile on clean exit.

## Protobuf

`internal/messaging/telemetry.proto` → `telemetry.pb.go`, generated by hand (no
`go:generate`, no Makefile target). Four near-identical copies of this schema exist in
the monorepo — `ingest/go`, `telemetryService/golang`,
`telemetryService/.../TelemetryService.Domain`, and `e2e/pkg/publisher`. Changing the
wire format means changing the consumer in `telemetryService/` too.

## IBT binary format

- **TelemetryHeader** (112 bytes at offset 0): version, tick rate (60–360 Hz), session
  info offset, var header offset, buffer offset/length
- **DiskHeader** (32 bytes): start date (unix), start/end time, lap count, record count
- **VarHeaders**: per-variable name, type (uint8/bool/int32/string/float32/float64),
  and offset within the tick buffer
- **Tick buffers**: contiguous fixed-width records at `BufOffset`, `BufLen` each
- Session info is YAML in Windows-1252, transcoded in `ibt/headers/session.go`

## Related docs

`../../learnings/` holds the design analysis: `ordered-ingest.md` (ordering
guarantees, wire-codec benchmarks — zstd wins, the SubSessionID=0 problem),
`ordered-ingest-plan.md`, `ibt-format-and-go-parser.md`, `roadmap.md`.
