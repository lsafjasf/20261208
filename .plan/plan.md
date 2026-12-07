# Plan

1. Scaffold go.mod (go 1.24, stdlib only) + series package (samples, provenance points, block detection, mock data)
2. impute package: v1 block-mean and v2 linear-interpolation methods, every estimate tagged method+version
3. store package: atomic JSON persistence
4. ledger package: versioned estimate tables (separate files, never mixed), acceptances, rollback checkpoints
5. review package: upstream backfill -> supersede estimates, flip provenance, re-evaluate affected metrics
6. render package: tabwriter side-by-side original vs candidate values
7. cmd/demo end-to-end run + tests + README
