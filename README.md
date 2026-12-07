# 20261208

Repository initialized for 20261208.

## 复习卡片流水线（Go 1.24，仅标准库）

从课程材料抽取复习卡片并维护学习队列，覆盖完整性校验、重复合并、
课程更新失源处理与 JSON 审计报告。

### 需求映射

- **完整性门槛**：题干、答案、出处缺任一项即拒绝进入学习队列，拒绝原因
  写入报告的 `rejected`（`internal/deck/validate.go`）。
- **多种问法 mock**：本地 mock 材料（`internal/material/mock.go`）为每个
  知识点配置多种问法，抽取时每个问法生成一张候选卡（`material.go`）。
- **合并重复卡**：同一概念的卡片合并为一张；同材料的问法变体收入
  `altStems`，跨材料重复卡保留在 `mergeOf`，所有来源取并集去重，学生已有
  答案原样保留并按来源卡 ID 可追溯（`internal/deck/merge.go`）。
- **课程更新**：用引用索引（`RefIndex`）只重算引用失效的卡片，未受影响
  的卡片与进度完全不动（`internal/deck/update.go`）。
- **失源暂停**：来源全部失效的卡片置为 `orphaned` 暂停复习，作答历史一条
  不删；部分失效则移除坏来源后继续学习；来源恢复时自动重新激活。
- **JSON 产物**：失源判断 `orphanDecisions`、合并来源 `mergeSources`、
  进度快照 `progressSnapshots` 与学习队列共同写入一个 JSON 文件
  （`internal/report/report.go`）。

### 目录

- `cmd/reviewcards`：命令行入口。
- `internal/deck`：卡片领域模型、校验、合并、更新。
- `internal/material`：mock 课程材料（v1/v2 两版）与抽取器、引用索引。
- `internal/pipeline`：端到端编排，含模拟学生作答。
- `internal/report`：JSON 报告结构与序列化。

### 运行

```bash
go test ./...
go run ./cmd/reviewcards -output artifacts/review_report.json
```

不带 `-output` 时报告输出到 stdout。v2 mock 删除了运行时材料，可在报告中
观察到 `sysmon` 卡片失源暂停而历史保留，以及 GMP 卡片失去一个来源后仍
保持 active。
