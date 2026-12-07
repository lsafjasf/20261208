# DST 日界线账本

This is a dependency-free Go 1.24 program for replaying DST day-boundary
hours, preserving both regional local time and unified UTC coordinates, and
keeping timezone switches and manual corrections as new versions instead of
rewriting historical summaries.

## Boundary Fixture

The replay uses a deterministic local mock zone `Mock/Coast_DST_2026`. Its
minimal TZif binary is generated in `internal/mockzone` and loaded with
`time.LoadLocationFromTZData`, so boundary resolution is performed by the Go
standard library rather than a custom DST table.

| Boundary | Regional change | Raw wall | Unified coordinate |
| --- | --- | --- | --- |
| Spring forward, 2026-03-08 | `02:00 LST (+08:00)` jumps to `03:00 LDT (+09:00)` | `2026-03-08T02:00:00` does not exist | transition anchor `2026-03-07T18:00:00Z` |
| Fall back, 2026-11-01 | `02:00 LDT (+09:00)` returns to `01:00 LST (+08:00)` | `2026-11-01T01:00:00` repeats | first `2026-10-31T16:00:00Z`; second `2026-10-31T17:00:00Z` |

`time.Date` does not reject nonexistent or ambiguous walls. The probe artifact
records the exact Go 1.24 `time.Date` and transition-edge results. The ledger
therefore keeps the requested raw local wall unchanged and adds explicit
`exists`, `occurrence`, and `resolution` fields.

## Coordinate And Version Rules

- Every affected hour stores `original_local_time`, original zone/offset,
  `unified_time` in RFC3339 UTC, Unix seconds, and the standard-library unified
  zone/offset.
- The spring gap is retained as a coordinate marker but excluded from totals.
- The repeated fall hour has two coordinate rows with occurrence ordinals `1`
  and `2` and distinct UTC instants.
- Switching the reporting calendar from the mock DST zone to `Asia/Shanghai`
  only creates `summary-v2`; `summary-v1` and `original-coordinates.json` are
  not rewritten.
- Backfill and manual reconciliation are append-only revision records. They add
  new coordinates; `summary-v3` includes them while v1 remains the root
  historical summary.
- `internal/ledger/store.go` provides atomic JSON writes and
  `WriteNewFile`, which refuses to replace an existing immutable artifact.

## Generated JSON

Run the replay:

```bash
go run ./cmd/dstdayledger --out output
```

Important artifacts:

- `output/original-coordinates.json`: 49 original coordinate rows for the two
  boundary days.
- `output/revision-sequence.json`: timezone-switch lineage, one backfill
  coordinate, and one manual reconciliation coordinate.
- `output/boundary-stdlib-probe.json`: Go standard-library observations for
  missing, ambiguous, and transition-instant walls.
- `output/summaries/summary-v1-regional-mock.json`: frozen mock-calendar
  summary.
- `output/summaries/summary-v2-asia-shanghai-switch.json`: same coordinates
  regrouped under `Asia/Shanghai`.
- `output/summaries/summary-v3-revised-regional-mock.json`: new version with
  the appended revision coordinates.
- `output/manifest.json`: artifact sizes and SHA-256 hashes.

The deterministic totals are:

- v1 mock `2026-03-08`: 23 counted hours, 1 gap, value `5086`.
- v1 mock `2026-11-01`: 25 occurrences, 2 repeated rows, value `5322`.
- v2 Shanghai `2026-10-31`: the fall midnight LDT coordinate maps to
  `23:00 CST`; value `102`.
- v2 Shanghai `2026-11-01`: 24 rows and value `5220`.
- v3 mock `2026-11-01`: 27 rows, revision addition `20`, final value `5342`.

## Validation

```bash
gofmt -w cmd internal
go vet ./...
go test ./... -count=1
```

The test suite uses Go 1.24 semantics and verifies the generated TZif
transitions, raw/UTC round trips, repeated coordinates, version totals, JSON
artifact existence, deterministic replay, and the immutable-file guard.
