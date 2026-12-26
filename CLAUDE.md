# CLAUDE.md

## What this is

A self-hosted iRacing telemetry pipeline originally built to run on a **Raspberry Pi 5 with 16 GB RAM** (4× Cortex-A76; not the 8 GB model) or a typical VPS or mini PC. Size memory and CPU for the Pi 5 (16 GB) unless told otherwise. Ingest uplinks are assumed to be at least 100 Mbit/s: LAN, Wi-Fi, or residential fibre to a cloud server. It is a monorepo with three independent Go modules and a React app. None of them share a workspace (`go.work`), so run Go commands from inside each module.

The goal is to ingest race data and give an engineer the best tools to analyse it. The data comes from sim racing, but designs should learn from real motorsport: for analysis features, check how real teams do it (start with `learnings/`) and say where we differ and why. Copy their engineering workflows, not their infrastructure scale.

This is also a place to experiment with new tech; the current focus is agentic engineering. Suggest new tools when they fit, but explain the trade-off and ask before adding one.

```
ingest/go (CLI, runs on the PC holding .ibt files)
   │  POST /api/ingest   protobuf, zstd content-encoding
   ▼
telemetryService/golang (:8010) ──ILP/HTTP──▶ QuestDB ◀──PG wire (:8812)── same service (reads)
   │  REST /api/sessions/...
   ▼
dashboard (Vite + React, proxies /api → :8010)
```

Traefik fronts everything in docker compose (`/dashboard`, `/api`, `/grafana`, `/prometheus`, `/questdb`, `/net-dash`). There is no message queue: RabbitMQ was removed. The source `.ibt` files act as the durable buffer.

**`ingest/go/CLAUDE.md` covers the ingest CLI in depth**: data flow, batching and backpressure, config env vars, the `ibt` submodule, and data quirks. Read it before touching ingest.

## Commands

```bash
# Full stack
cp .env.template .env
make build             # ingest + telemetry binaries (each module's bin/) + dashboard build
make restart-dev        # build from source; runs `down -v`, which WIPES the QuestDB volume
make restart-lite       # rebuild without wiping volumes
make restart            # prod compose (docker-compose.yml, GHCR images); also runs `down -v`, WIPES QuestDB
# the *-p variants use podman and wipe (or not) the same way

# Ingest (the working dir must be ingest/go because it loads .env from cwd)
cd ingest/go && go run ./cmd/ingest --telemetryPath /path/to/ibt
# ingest/go/.env may point at the Pi. For a local stack, prefix with INGEST_URL=http://localhost:8010/api/ingest
make test-ingest        # this module's tests; plain `make test` runs the ibt submodule instead

# Telemetry service
cd telemetryService/golang
QUESTDB_PORT=9002 go run ./cmd/telemetry-service   # compose maps QuestDB HTTP 9000 -> 9002; the default is 9000
go test -race ./...
go test -race -run TestName ./internal/api/

# Dashboard (pnpm)
cd dashboard
pnpm dev                # :3000; API_URL overrides the proxy target
pnpm build              # tsc -b && vite build
pnpm test:build         # type-check only
pnpm lint               # biome check --write (rewrites files)
pnpm exec biome check   # same check, read-only
node --test lib/lib.test.ts   # unit tests (no package.json script)

# E2E: testcontainers spins up QuestDB and the telemetry service, so Docker is required
cd e2e && go test ./tests/ -v -short     # -short skips the 5M-record case
make e2e-netsim / make e2e-resources   # upload sandbox: ingest → toxiproxy+tc → service → QuestDB; see learnings/upload-bottleneck.md
```

## Gates

Run these for each area a change touches:

| Area              | Gate                                                                                      |
| ----------------- | ----------------------------------------------------------------------------------------- |
| telemetry service | `cd telemetryService/golang && go vet ./... && go test -race ./...`                       |
| ingest            | `cd ingest/go && go vet ./... && go test -race ./internal/...`                            |
| dashboard         | `cd dashboard && pnpm test:build && pnpm exec biome check && node --test lib/lib.test.ts` |

Lefthook (`lefthook.yml`) runs `biome check` on staged dashboard files before each commit. Once per clone: `cd dashboard && pnpm install && pnpm exec lefthook install`.

## Conventions

- Commit messages: `type: summary`, 1 line, 2 at most. Types: feat, fix, perf, refactor, chore, docs.
- Field comments (TS interfaces, Go structs): put them at the end of the field's line if they fit. Otherwise put them in the comment above the type and name the field; never on their own line between fields.

## Architecture notes

### Telemetry service (`telemetryService/golang`)

- `cmd/telemetry-service/main.go` does the wiring. On startup it creates the QuestDB tables over HTTP (`adapter/questdb/schema.go`) and **exits if QuestDB is unreachable**.
- **Write path:** `api/ingest.go` decodes zstd + protobuf and hands off to `queue.Queue`. The queue has one router that shards batches to workers by **UTC day of the first point's timestamp**, which matches QuestDB's `PARTITION BY DAY`. Each worker coalesces queued batches (up to `QUEUE_MAX_MERGE`), sorts them by timestamp, and writes via the ILP `sender_pool`. The design minimises QuestDB O3 (out-of-order) writes, which are the throughput ceiling. See `learnings/ordered-ingest*.md`.
- **Read path:** handlers → `domain.Repository` → `adapter/questdb/reader.go`. Queries are **sqlc-generated** from `internal/db/queries/*.sql` into `internal/db/generated/` (config in `internal/db/sqlc.yaml`). Edit the `.sql` files and rerun `sqlc generate` in `internal/db/`. Never hand-edit `generated/`.
- Tables: `TelemetryTicks` (the ticks), `SessionUploads` and `Tracks`. `TelemetryTicks` is WAL with `DEDUP UPSERT KEYS(timestamp, session_id)`, so re-ingesting a file is idempotent. The PG credentials `admin:quest` are hardcoded in `main.go`.
- The Prometheus metrics server starts separately in `metrics.MetricsHandler()`.

### Wire format

Four near-identical copies of `telemetry.proto` exist: `ingest/go`, `telemetryService/golang/internal/messaging`, `e2e/pkg/publisher`, and the legacy C# service. A wire change means updating the producer, the consumer and the e2e publisher together.

### Dashboard (`dashboard/`)

- TanStack Router uses file-based routes in `src/routes/`. `src/routeTree.gen.ts` is generated by the Vite plugin, so don't edit it.
- `components/`, `hooks/` and `lib/` sit at the dashboard root, not under `src/`. Data fetching uses SWR with `lib/Fetch.tsx`. Maps are MapLibre wrappers in `components/ui/map/`, and charts use Recharts.
- `VITE_BASE_PATH` sets the base (`/dashboard` behind Traefik).
- API responses are gzip-compressed, so use `curl --compressed` when debugging.

### Legacy

- `telemetryService/telemetryService/` is the old C# (.NET 8) RabbitMQ consumer. It is not on the production path.

## Further reading

`learnings/` holds design notes: the ordered-ingest analysis and plan, the IBT format, the roadmap, and ML ideas. It is a gitignored symlink to `~/telstack-knowledge/learnings`, a separate private repo (`OJPARKINSON/telstack-knowledge`) shared across machines. Its `CLAUDE.md` has the index; commit and push edits there, not here. `docs/architecture-reference.md` describes how a real race team's platform is shaped (message bus, tiered stores). It is aspirational, not the current design.
