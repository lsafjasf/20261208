#!/usr/bin/env bash
set -euo pipefail

GO="${GO:-go}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

"$GO" vet ./...
"$GO" test ./... -count=1
"$GO" run ./cmd/defectreview demo -dir ./demo-data
