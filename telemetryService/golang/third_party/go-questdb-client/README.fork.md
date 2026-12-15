# go-questdb-client v4.3.1, local fork

Upstream sources of `github.com/questdb/go-questdb-client/v4` v4.3.1 (tests omitted), plus
`qwp_bulk.go`: `AppendColumns`, a bulk column append for the QWP sender. Wired in with a
`replace` in `../../go.mod`. Why: learnings/ingest-10x.md (per-value name validation and column
lookup were ~30% of the service's CPU). Drop the fork if upstream gains an equivalent.
