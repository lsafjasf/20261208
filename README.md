# blockimpute — 成块缺失填补与版本化估计账本

仅使用 Go 1.24 标准库（`encoding/json`、`text/tabwriter`、`os`、`time` 等，无第三方依赖）实现的本地
mock 流水线：检测成块缺失 → 分方法版本生成候选值 → 接受记录与回退位置落 JSON → 上游补数到达后
重新评估受影响指标。

## 运行

```bash
go run ./cmd/demo     # 端到端演示，产物写入 ./data
go test ./...         # 全部单元测试与端到端测试
go vet ./...
```

## 包结构

- `series`：原始样本、带来源标记（`observed` / `estimated`）的点、成块缺失检测、本地 mock 数据
- `impute`：估计方法接口与估计记录；`block_mean` 为 v1，`linear_interpolation` 为升级后的 v2
- `ledger`：版本化估计账本，每个版本独立 JSON 表，外加接受记录与回退检查点
- `review`：上游补数处理，旧估计标记为 `superseded`，点翻转为观测值并重算指标
- `store`：缩进 JSON 的原子写入（临时文件 + rename）
- `render`：`text/tabwriter` 并列展示原值与候选值、来源与方法版本
- `cmd/demo`：完整工作流编排

## 落盘 JSON（`./data`）

- `missing_pattern.json`：缺失模式（块 ID、起止时间、位置、长度）
- `methods.json`：方法目录（名称、版本、说明）
- `ledger/estimates/ledger-v1.json`、`ledger-v2.json`：两张独立估计表，永不混表
- `ledger/acceptances.json`：逐条接受记录（含方法、版本、位置、时间、备注）
- `ledger/checkpoints/cp-pre-backfill.json`：回退位置（版本状态、每条估计状态、点快照）
- `series/*.json`：各版本填充后与回退/补数后的序列快照
- `reviews/backfill-*.json`：上游补数评审报告，含受影响位置、被取代估计与重算前后指标

## 关键不变量

- **来源可区分**：每个点带 `provenance`，估计值额外带 `estimate_id`，读者始终知道哪些是观测、哪些是估计。
- **方法升级不覆盖历史**：v2 上线只新增 `ledger-v2.json` 并把 v1 标记为 `superseded`；v1 每行仍标明
  `block_mean/v1`，两种估计不会出现在同一张表里。
- **估计不可变**：接受后状态只能流转为 `superseded` / `rejected`，重算结果另起新版本与新估计 ID。
- **回退可审计**：回退依据检查点恢复版本与估计状态，新版本表保留并标记 `rolled_back`，不删除历史。
- **上游补数重评**：补数到达时先存检查点，再把对应估计标记为被上游取代，点翻转为观测值，
  并在评审报告中保存受影响指标的前后对照。
