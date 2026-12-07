#!/usr/bin/env bash
# 可重放的端到端场景：mock 演练 -> 冻结 r1 -> 迟到隔离 -> 回刷 -> 冻结 r2 -> 回退。
# 仅使用 Go 1.24 标准库，产物写入 artifacts/。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${1:-$ROOT/artifacts}"

BIN="$(mktemp -d)/summaryrank"
go build -o "$BIN" ./cmd/summaryrank

mkdir -p "$OUT/state/inbox"
# 迟到指标属于输入侧，复制到本次运行的收件箱。
cp "$ROOT/artifacts/state/inbox/20261208T021538-late_metrics.json" \
   "$OUT/state/inbox/20261208T021538-late_metrics.json"

RUN=("$BIN")

T0="2026-12-08T02:14:45+08:00"
T1="2026-12-08T02:15:32+08:00"
T_LATE="2026-12-08T02:15:38+08:00"
T_BF="2026-12-08T02:15:47+08:00"
T2="2026-12-08T02:16:04+08:00"

echo "== 1. 本地 mock 演练候选原因 =="
"${RUN[@]}" rehearse --artifacts "$OUT" --at "$T0"

echo "== 2. 冻结 r1 输入并生成摘要 =="
"${RUN[@]}" freeze --artifacts "$OUT" --at "$T1" \
  --round r1 \
  --metrics data/round1/metrics.json \
  --paragraphs data/round1/paragraphs.json

echo "== 3. 迟到指标入收件箱，验证不混入 r1 =="
"${RUN[@]}" receive --artifacts "$OUT" --at "$T_LATE" \
  --inbox "$OUT/state/inbox/20261208T021538-late_metrics.json" \
  --tag r1-postlate

echo "== 4. 回刷：仅重排受影响段落并保护锁 =="
"${RUN[@]}" backfill --artifacts "$OUT" --at "$T_BF" \
  --from r1 \
  --target r1-backfill-work \
  --metrics data/round2/metrics_r2.json \
  --paragraphs data/round2/paragraphs_r2.json \
  --backfill-id bf-20261208-01 \
  --reason "回刷补齐 12-07 晚间工单与埋点复核数据：首页转化率经口径复核上调并升级证据版本；退款率纳入延迟工单后进一步上行，样本量与证据版本同步更新。" \
  --tag r1-backfill

echo "== 5. 冻结 r2（含迟到指标与回刷值，新轮次不污染 r1） =="
"${RUN[@]}" freeze --artifacts "$OUT" --at "$T2" \
  --round r2 \
  --metrics data/round2/metrics_r2.json \
  --paragraphs data/round2/paragraphs_r2.json \
  --note "r2 新轮次：纳入 r1 冻结后到达的 m_live 与回刷修正值"

echo "== 6. 回退当前指针到 r1 冻结快照 =="
"${RUN[@]}" rollback --artifacts "$OUT" --at "$T2" --round r1 --tag r1-rollback

echo "done. artifacts regenerated under $OUT"
