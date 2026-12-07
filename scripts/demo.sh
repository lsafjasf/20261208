#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

DEMO_ROOT="${DEMO_ROOT:-artifacts/demo}"
mkdir -p "$DEMO_ROOT"
DATA="${DATA:-$DEMO_ROOT/archive.json}"
rm -f "$DATA" "$DATA.bak" "$DATA.lock"

archive() {
  go run ./cmd/archive --data "$DATA" "$@"
}

echo "== init =="
archive init

echo "== replay cross-era mock =="
archive replay

echo "== hint-only candidates for 李伟 =="
archive candidates --kind person --name 李伟

echo "== merge three observations (manual evidence required) =="
archive merge \
  ent-r-liwei-1912-teacher ent-r-liwei-1913-letter ent-r-liwei-1914-roster \
  --id ent-demo-liwei \
  --label "李伟（1912-1915，待考合并）" \
  --basis "同名、同校同职务、时间连续；先合并待复核" \
  --cite record:r-liwei-1912-teacher \
  --cite record:r-liwei-1913-letter \
  --cite record:r-liwei-1914-roster

echo "== expand merged names, sources and timeline =="
archive show ent-demo-liwei

echo "== restore each parent with its original timeline =="
archive split ent-demo-liwei --restore \
  --basis "撤销待考合并，恢复三个独立候选人" \
  --cite record:r-liwei-1912-teacher \
  --cite record:r-liwei-1913-letter \
  --cite record:r-liwei-1914-roster

echo "== revision chain =="
archive history --limit 4

echo "== verify revision + access hash chains =="
archive verify

echo "== tests =="
go test ./...

echo
echo "JSON archive: $DATA"
