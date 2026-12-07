# 20261208

# extreview — 极端值候选审查工作流

Go 1.24、仅标准库。把每轮观测的原始值、历史分布依据、来源证据、人工确认与
批量修复结果持久化到一个 JSON 文件，重开后仍可与上一轮对比，避免把真实极端
事件误判为录入错误而污染后续统计。

## 工作流

```
extreview mock --out mock1.json              # 本地 mock 边界数据
extreview ingest --state ./state --in mock1.json
extreview list --state ./state               # 查看候选与建议修复
extreview review --state ./state --id r10 \
  --decision keep --reason "verified large order"
extreview ingest --state ./state --in mock1.json   # 已确认项立即跳过
extreview batch-fix --state ./state          # 只修未确认候选
extreview report --state ./state             # 本轮 vs 上一轮对比
```

`--decision` 支持 `keep`（真实极端，保留）、`fix`（录入错误）、`defer`（搁置），
均必须带 `--reason` 人工理由。

## 规则要点

- 候选来源：历史分布（MAD 修正 z 分数，MAD 退化时 IQR 围栏兜底）与来源证据
  范围检查同时参与；NaN/Inf/缺失值走独立原因码。
- 原始值不可变：修复只写入 `appliedFixes`，`records` 中的原始值始终保留。
- 已确认记录：下一轮 `ingest` 立即跳过；`batch-fix` 也不会改写，防止连带改坏
  统计。
- 证据变更：每条证据有 SHA-256 指纹；证据字段变化后，已确认极端值重新进入
  候选队列并标记 `requeued`，旧结论置为 `active:false`，人工理由保留但不会
  直接维持原结论。
- 持久化：`review-state.json` 采用临时文件 + 原子重命名；目录访问通过
  Go 1.24 的 `os.Root` 限制在状态目录内。

## 代码结构

- `internal/domain`：核心类型，含可 JSON 序列化 NaN/Inf 的 `Number`
- `internal/detect`：分布统计与候选检测、建议修复
- `internal/evidence`：来源证据指纹与范围判断
- `internal/store`：JSON 原子持久化
- `internal/engine`：每轮摄入编排与候选/确认状态合并
- `internal/review`、`internal/batchfix`：逐条确认与批量修复
- `internal/mockdata`：本地边界 mock 数据
- `cmd/extreview`：CLI 入口

## 测试

```
go test -race ./...
```
