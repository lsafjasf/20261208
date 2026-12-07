#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

GO="${GO:-go}"
OUT="artifacts/decisionchain"
TMP_DIR="$(mktemp -d)"
SEED_COPY="$TMP_DIR/seed-copy"
trap 'rm -rf "$TMP_DIR"' EXIT

mkdir -p "$OUT" "$SEED_COPY"
cp artifacts/demo-data/*.json "$SEED_COPY/"

echo "==> format, vet and tests"
gofmt -w $(find . -name '*.go' -not -path './.git/*')
"$GO" vet ./...
"$GO" test -count=1 ./...

echo "==> validate connected seed JSON"
"$GO" run ./cmd/decisionchain validate \
  -dir artifacts/demo-data \
  -out "$OUT/validation.json"

echo "==> build dependency-chain report"
"$GO" run ./cmd/decisionchain report \
  -dir artifacts/demo-data \
  -out "$OUT/report.json"

echo "==> run deterministic overlap mock drill"
"$GO" run ./cmd/decisionchain mock overlap \
  -dir artifacts/demo-data \
  -out "$OUT/overlap-drill.json"

echo "==> recompute revocation impact"
"$GO" run ./cmd/decisionchain impact \
  -dir artifacts/demo-data \
  -decision DEC-FREEZE-01 \
  -out "$OUT/impact-freeze.json"

echo "==> render dependency-chain meeting minutes"
"$GO" run ./cmd/decisionchain minutes \
  -dir artifacts/demo-data \
  -out "$OUT/meeting-minutes.md"

echo "==> manual adjustment closed loop on a temporary copy"
"$GO" run ./cmd/decisionchain adjust action \
  -dir "$SEED_COPY" \
  -id DEMO-ADJ-001 \
  -at "2026-12-08T10:30:00+08:00" \
  -actor "周敏" \
  -action "ACT-API-02" \
  -field "dueBasis" \
  -value "Demo：GR-03 批次截止 2026-12-18；批准依据 EV-GRAY-05" \
  -reason "演示人工调整：保留旧值、旧链接和审计记录" \
  -basis "scripts/demo.sh；MTG-2026-12-07 U-DISC-12；EV-GRAY-05" \
  -evidence "EV-GRAY-05"

"$GO" run ./cmd/decisionchain validate \
  -dir "$SEED_COPY" \
  -out "$OUT/validation-after-adjust.json"

"$GO" run ./cmd/decisionchain report \
  -dir "$SEED_COPY" \
  -out "$OUT/report-after-adjust.json"

echo "==> demo complete: $OUT"
find "$OUT" -maxdepth 1 -type f -printf '%f\n' | sort
