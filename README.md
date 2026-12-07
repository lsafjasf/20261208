# 管理层指标摘要多因子排序（summaryrank）

面向管理层周报摘要的 Go 1.24 标准库实现。排序不允许“变化越大越靠前”，
而是让变化幅度、样本量、证据版本三个因子共同决定名次，并支持人工锁定结论、
冻结快照、迟到指标隔离、回刷重排与回退。

## 设计约束如何落地

- 回刷只重排受影响段落：`internal/summary` 的 `BuildBackfill` 仅让关联到
  回刷指标的非锁定段落，在它们原占槽位集合内按新得分重排；未受影响段落槽位与文案不动。
- 人工锁定结论不被覆盖：`config/paragraph_locks.json` 是锁台账，装配时锁定段落
  一律用锁台账文案并计算内容哈希；`pinPosition` 段落固定槽位，不参与重排。
- 三因子同时排序：定稿归一化权重 变化幅度 0.40 / 样本量 0.30 / 证据版本 0.30，
  见 `internal/rank`；样本量按 `log10(n+1)/log10(ref+1)` 饱和，证据按版本序数打分。
- 纳入/排除闸门：最小样本 500、最低证据版本 v2，deprecated 口径直接排除，
  每个指标都落 `includeReasons` 或 `excludeReasons`。
- 权重分步调整与回放：`config/weights.json` 记录每次单因子调整及依据，
  `internal/weights` 加载时回放步骤链并校验最终归一化权重。
- 冻结后输入不可变：`freeze` 生成 `artifacts/state/snapshots/<round>.json` 与
  输入指纹，登记到 `state.json`；之后到达的指标只进收件箱，不并入已冻结轮次。
- 回退恢复冻结快照：`rollback` 把当前指针恢复到指定轮次，并按该快照重渲染摘要。
- 候选原因先在本地 mock 演练：`testdata/mock/mock_metrics.json` 含小样本与废止口径
  两个陷阱指标，`internal/rehearse` 输出三候选对比报告 `artifacts/mock_rehearsal.json`。

## 目录结构

- `config/weights.json`：权重依据、分步调整链、刻度与闸门参数。
- `config/paragraph_locks.json`：人工锁定结论与位置固定台账。
- `data/round1`、`data/round2`：两轮指标与段落草稿输入。
- `testdata/mock/mock_metrics.json`：本地演练数据集。
- `internal/rank`：闸门、三因子打分、纳入/排除理由。
- `internal/weights`：权重归一化与步骤链回放校验。
- `internal/summary`：段落装配、锁覆盖、位置固定与回刷作用域重排。
- `internal/backfill`：回刷计划、指标指纹与逐段变化报告。
- `internal/rehearse`：本地 mock 候选原因演练。
- `internal/store`：规范化 JSON、SHA-256、冻结快照与状态台账。
- `internal/render`：管理层 Markdown 摘要渲染。
- `cmd/summaryrank`：CLI 入口。

## 命令

```bash
# 1. 本地 mock 演练候选权重
go run ./cmd/summaryrank rehearse --at 2026-12-08T02:14:45+08:00

# 2. 冻结一轮输入并生成摘要
go run ./cmd/summaryrank freeze --round r1 \
  --metrics data/round1/metrics.json \
  --paragraphs data/round1/paragraphs.json

# 3. 迟到指标入收件箱（不污染已冻结轮次）
go run ./cmd/summaryrank receive \
  --inbox artifacts/state/inbox/20261208T021538-late_metrics.json --tag r1-postlate

# 4. 回刷：仅重排受影响段落，保护锁定结论
go run ./cmd/summaryrank backfill --from r1 --target r1-work \
  --metrics data/round2/metrics_r2.json \
  --paragraphs data/round2/paragraphs_r2.json \
  --backfill-id bf-20261208-01 --reason "..." --tag r1-backfill

# 5. 新轮次冻结（纳入迟到指标与回刷值）
go run ./cmd/summaryrank freeze --round r2 \
  --metrics data/round2/metrics_r2.json \
  --paragraphs data/round2/paragraphs_r2.json

# 6. 回退当前指针到 r1 冻结快照
go run ./cmd/summaryrank rollback --round r1 --tag r1-rollback
```

一条命令重放完整时间线：

```bash
scripts/run_scenario.sh artifacts
```

产物写入 `--artifacts`（默认 `artifacts/`），可指向临时目录做无副作用验证。

## 测试

```bash
go test ./...
go test -race ./...
```
