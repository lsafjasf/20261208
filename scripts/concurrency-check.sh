#!/usr/bin/env bash
# 用真实 CLI 二进制启动两个独立进程，对同一 JSON 存储并发提交冲突交接任务，
# 验证 flock + 唯一生效记录保证只有一个进程生效。
set -u
cd "$(dirname "$0")/.."

GO_BIN="${GO:-go}"
if [ -x /home/hj/go124/go/bin/go ]; then
  GO_BIN=/home/hj/go124/go/bin/go
fi
export GOTOOLCHAIN=local

"$GO_BIN" build -o bin/handover ./cmd/handover || exit 1
D="$(mktemp -d /tmp/ho-conc-XXXXXX)"
echo "store=$D"

./bin/handover apply -store "$D" -key mock-conflict-A -to u-bob   >"$D/a.out" 2>&1 &
PA=$!
./bin/handover apply -store "$D" -key mock-conflict-B -to u-carol >"$D/b.out" 2>&1 &
PB=$!

wait "$PA"; EA=$?
wait "$PB"; EB=$?
echo "process A (mock-conflict-A -> u-bob)    exit=$EA"
echo "process B (mock-conflict-B -> u-carol) exit=$EB"
grep -H -E "交接已生效|冲突拦截" "$D/a.out" "$D/b.out" || true

"$GO_BIN" run ./cmd/handover effective -store "$D"
"$GO_BIN" run ./cmd/handover conflicts -store "$D"

python3 - "$D" <<'PY'
import json, sys
d = sys.argv[1]
eff = json.load(open(d + "/effective-handoff.json"))["records"]
conf = json.load(open(d + "/conflicts.json"))
hos = json.load(open(d + "/handoffs.json"))["handoffs"]
assert len(eff) == 1, eff
assert len(conf) == 1, conf
assert len(hos) == 1, hos
rec = next(iter(eff.values()))
print(f"ASSERT_OK unique_effective={rec['idempotency_key']} winner={rec['handoff_id']} conflicts={len(conf)} handoffs={len(hos)}")
PY
