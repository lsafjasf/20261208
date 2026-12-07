# 20261208

## 会议议题结论台账（decisionledger）

用 Go 1.24 标准库实现的本地决策台账。它把同一稳定议题在不同会议中的讨论
归并成版本，显式锁定结论与参与人证据，并把争议、会议版本、行动变化分别保存。
相近措辞只会被标注，不会自动重写已经确认的结论。

### 核心规则

- **相似措辞不触发改写**：`internal/similar` 对中文按字与相邻二元组、英文按词
  做确定性 Dice 相似度检测。新发言只追加 `similar` 标注；`LockConclusion` 是唯一
  能创建或更新结论的入口，锁定后再次锁定会被拒绝。
- **本地 mock 可复现**：`internal/mock` 固定生成首次会议、续会近似措辞、
  明确反对意见和三层任务依赖，不访问网络。
- **稳定议题跨会议连接**：所有版本都属于同一个 `TopicID`；
  `TopicVersion.PreviousVersionID` 连接上一版本，会议快照另存于 `meetings.json`。
- **结论锁定带参与人证据**：证据绑定 `participant + discussionId + stance + excerpt`；
  缺少证据或引用不属于当前议题版本时锁定失败。
- **反对意见不随锁定消失**：`oppose` 发言同时进入版本 `dissents` 与
  `disputes.json`；锁定、重开都不会删除。
- **撤回同步检查下游**：`WithdrawProposal` 在同一次调用中计算依赖图的全部下游闭包。
  直接任务进入 `review_required`，下游任务进入 `blocked`，已完成任务标记为
  `stale_completed`；每次变化写入 `action-changes.json`。
- **重开必须说明依据**：`ReopenConclusion` 要求操作人、理由、依据和议题内讨论证据
  非空；旧结论进入不可变历史快照，当前状态变为 `reopened`。

### 需求与实现对照

| 要求 | 实现位置 | 可验证证据 |
| --- | --- | --- |
| 相近措辞不改写已确认结论 | `internal/ledger/topic.go`；`conclusion.go` 显式锁定入口 | `TestLockedConclusionSurvivesSimilarWordingInNextMeeting` |
| 相似措辞可在本地 mock 复现 | `internal/mock/fixture.go` 的 `SecondMeeting` | `DISC-005` 与结论相似度 `0.5`，与 `DISC-001` 约 `0.69` |
| 争议、会议版本、行动变化另存 JSON | `internal/store/store.go` | `disputes.json`、`meetings.json`、`action-changes.json` |
| 议题版本归并讨论 | `domain.Topic.Versions` + `AddMeeting` | `topics.json` 中 `TPV-STDLIB-API-V1/V2` |
| Go 1.24 标准库锁定结论并保存参与人证据 | `internal/ledger/conclusion.go` | `topics.json` 的 `conclusion.evidence[]` |
| 撤回提案同步检查下游任务 | `internal/ledger/withdrawal.go` | `TestWithdrawalChecksDirectAndDownstreamTasks` |
| 稳定议题标识连接跨会议版本 | `TopicID` + `PreviousVersionID` | `TPV-STDLIB-API-V2.previousVersionId = TPV-STDLIB-API-V1` |
| 反对意见不因结论锁定消失 | `TopicVersion.Dissents` + `disputes.json` | `DISC-003` 在锁定、续会、重开后仍保留 |
| 重开需说明依据 | `ReopenConclusion` + `ReopenRecord` | 无理由/依据时返回 `ErrMissingBasis` |

### 快速开始

```bash
go test ./...
go run ./cmd/decisionledger demo
go run ./cmd/decisionledger status -dir artifacts/demo-data
go run ./cmd/decisionledger report -dir artifacts/demo-data
```

`demo` 依次完成：

1. 用 `DISC-001/002/004` 锁定结论，保存三名参与人的证据。
2. 追加第二次会议 `TPV-STDLIB-API-V2`，其中 `DISC-005` 是相近措辞；原结论保持
   完全不变，新发言只得到相似标注。
3. 撤回 `PROP-STDLIB-LOCK`，直接任务 `TASK-API-01/02` 与下游
   `TASK-DOC-01/TASK-REL-01` 同步变化。
4. 无依据重开被拒绝。
5. 带续会讨论依据重开成功，旧结论、参与人证据和反对意见都进入历史。

### 交互命令

```bash
# 显式锁定；-evidence 必须是当前议题版本内的讨论 ID
go run ./cmd/decisionledger lock -dir artifacts/demo-data \
  -topic TOPIC-STDLIB-API -version TPV-STDLIB-API-V2 \
  -text "..." -by 林舟 -evidence DISC-005

# 追加发言；只追加相似标注，不改写任何已锁定结论
go run ./cmd/decisionledger discuss -dir artifacts/demo-data \
  -topic TOPIC-STDLIB-API -version TPV-STDLIB-API-V1 \
  -id DISC-006 -participant 许岚 -stance oppose -text "..."

# 撤回并立即检查下游
go run ./cmd/decisionledger withdraw -dir artifacts/demo-data \
  -proposal PROP-STDLIB-LOCK -by 林舟 -reason "..."

# 重开必须同时提供理由、依据和议题内讨论证据
go run ./cmd/decisionledger reopen -dir artifacts/demo-data \
  -topic TOPIC-STDLIB-API -version TPV-STDLIB-API-V1 \
  -actor 许岚 -reason "..." -basis "..." -evidence DISC-005
```

### JSON 产物

默认写入 `artifacts/demo-data/`：

- `topics.json`：稳定议题、全部版本、讨论、当前结论、参与人证据、历史快照、
  重开记录与异议。
- `meetings.json`：每次会议不可变快照及其包含的议题版本。
- `disputes.json`：支持/反对讨论 ID 与未决状态；锁定结论不会自动关闭争议。
- `proposals.json`：提案原文、撤回人、原因和时点。
- `tasks.json`：任务当前状态与依赖边。
- `action-changes.json`：撤回引起的直接任务与下游任务状态变化。
- `report.json`：汇总审计视图。

### 代码结构

- `internal/domain`：稳定议题、版本、讨论、结论证据、争议、提案、任务和变更类型。
- `internal/similar`：本地确定性近似措辞检测。
- `internal/mock`：跨会议与下游任务 mock 夹具。
- `internal/store`：六类记录的分文件原子 JSON 存储。
- `internal/ledger`：版本归并、结论锁定/重开、撤回传播和报告构建。
- `internal/cli` + `cmd/decisionledger`：命令入口。

### 边界

- 相似检测是本地词面算法，只用于提示复核；它不推断语义等价，也不自动锁定结论。
- 撤回是本地状态传播，不向外部任务系统发送请求；“同步”指一次调用内完成全部
  下游闭包计算与状态落盘。
- 模块声明 `go 1.24`，无第三方依赖，可离线运行与测试。
