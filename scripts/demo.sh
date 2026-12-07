#!/usr/bin/env bash
# Reproduce the full batch import -> partial quarantine -> duplicate
# submission replay -> repair -> failed-only retry -> verify flow and pin
# the per-batch JSON manifest with checksums under artifacts/batches.
set -euo pipefail

cd "$(dirname "$0")/.."

BATCH_ID="batch-20261208-0003"

echo "==> [1/7] regenerate deterministic mock batch (bad encoding + duplicate PK)"
go run ./cmd/batchimport mock

echo "==> [2/7] clean prior run state (fixtures under testdata are regenerated)"
rm -rf artifacts/state artifacts/quarantine artifacts/batches
mkdir -p artifacts/batches

echo "==> [3/7] first import: good rows commit, bad rows isolate with raw bytes"
go run ./cmd/batchimport import

echo "==> [4/7] repeat the identical submission (cross-process idempotent replay)"
go run ./cmd/batchimport import | tee /tmp/batchimport-replay.log
grep -q "replayed=true" /tmp/batchimport-replay.log

echo "==> [5/7] repair: build retry.csv from the 5 isolated items with NEW row numbers"
go run ./cmd/batchimport repair

echo "==> [6/7] retry only the failed items under a new attempt"
go run ./cmd/batchimport retry

echo "==> [7/7] verify manifest seal and every checksum"
go run ./cmd/batchimport verify

echo
echo "==> run Go test suite (including race detector)"
go test -race ./...

echo
echo "Demo complete. Pinned manifest: artifacts/batches/${BATCH_ID}.json"
