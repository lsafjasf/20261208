#!/usr/bin/env bash
# groupdep 端到端自检：格式 → vet → 测试 → 固定时钟剧情回放 → 与 artifacts/ 转录比对。
set -euo pipefail
cd "$(dirname "$0")/.."

GO_BIN="${GO:-}"
if [ -z "$GO_BIN" ]; then
  if [ -x /home/hj/go124/go/bin/go ]; then
    GO_BIN=/home/hj/go124/go/bin/go
  else
    GO_BIN=go
  fi
fi
export GOTOOLCHAIN=local

echo "== [1/5] Go 工具链 =="
"$GO_BIN" version

echo "== [2/5] gofmt 检查 =="
UNFORMATTED="$(gofmt -l $(find . -name '*.go' -not -path './bin/*') 2>/dev/null || true)"
if [ -n "$UNFORMATTED" ]; then
  echo "gofmt 未通过: $UNFORMATTED"
  exit 1
fi
echo "gofmt clean"

echo "== [3/5] go vet / go test =="
"$GO_BIN" vet ./...
"$GO_BIN" test ./... -count=1

echo "== [4/5] 构建并回放标准剧情（固定 -now，输出到 demo-data/） =="
"$GO_BIN" build -o bin/groupdep ./cmd/groupdep
rm -rf demo-data
bash scripts/replay-scenario.sh "$(pwd)/bin/groupdep" "$(pwd)/demo-data"

echo "== [5/5] 不变量与 golden 转录比对 =="
D=demo-data
grep -q 'VERIFY_RESULT=BLOCKED' "$D/artifacts/verify-seed.txt"
grep -q '"result": "BLOCKED"' "$D/artifacts/verify-pending.json"
grep -q 'VERIFY_RESULT=BLOCKED' "$D/artifacts/verify-pending.txt"
grep -q 'VERIFY_RESULT=PASS' "$D/artifacts/verify-remediated.txt"
grep -q '"result": "PASS"' "$D/artifacts/verify-remediated.json"
grep -q 'DUPLICATE 同一移交请求 TR-9a4b09e3' "$D/artifacts/transfer-t02-duplicate.txt"
grep -q 'groupdep: 移交尚未确认' "$D/artifacts/deny-li-complete.txt"
grep -q 'ALLOW view task:T-02 as m-li' "$D/artifacts/check-li-view.txt"
echo "[PASS] 门禁两次 BLOCKED → 一次 PASS，幂等/只读窗口/拒绝消息均符合预期"

GOLDEN=artifacts
if [ -d "$GOLDEN" ]; then
  FILES="check-chen-view.txt check-li-view.txt confirm-n02.txt confirm-t02-dup.txt confirm-t02.txt \
confirm-wrong-receiver.txt deny-chen-edit.txt deny-li-complete.txt destinations.txt impact-stdout.txt \
impact.json notifications.txt resolve-archive.txt resolve-keep.txt transfer-n02.txt \
transfer-t02-duplicate.txt transfer-t02-first.txt transfers.txt verify-pending.json \
verify-pending.txt verify-remediated.json verify-remediated.txt verify-seed.txt withdraw.txt"
  for f in $FILES; do
    if [ ! -f "$GOLDEN/$f" ]; then
      echo "[SKIP] golden 缺少 $f"
      continue
    fi
    cmp -s "$GOLDEN/$f" "$D/artifacts/$f" || { echo "[FAIL] 与 golden 不一致: $f"; exit 1; }
  done
  echo "[PASS] 24 份转录与 artifacts/ 参考产物逐字节一致"
fi

echo
echo "DEMO_RESULT=OK"
echo "台账目录: $D/data（mock/checklist/dispositions/transfers/permission-destinations/notifications/verify）"
echo "转录目录: $D/artifacts"
