#!/usr/bin/env bash
# 端到端演示：Go 1.24 纯标准库课程负责人交接闭环。
set -euo pipefail
cd "$(dirname "$0")/.."

GO_BIN="${GO:-go}"
if [ -x /home/hj/go124/go/bin/go ]; then
  GO_BIN=/home/hj/go124/go/bin/go
fi
export GOTOOLCHAIN=local

echo "== go version =="
"$GO_BIN" version
echo "== go vet =="
"$GO_BIN" vet ./...
echo "== go test =="
"$GO_BIN" test ./... -count=1
echo "== demo =="
"$GO_BIN" run ./cmd/handover demo -store ./handover-demo-data
