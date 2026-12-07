# 20261208

## 同伴互评锚点与过期治理（Go 1.24，仅标准库）

作品更新后，同伴互评如果仍挂在旧段落上，评论文字可能看似完整，评的却是已被改写
或删除的内容。本项目用 Go 1.24 标准库实现一条可复现闭环：段落锚点绑定内容哈希，
换版时只让受影响评论过期；重复分配合并为一份；转交必须确认当前作品版本；过期评论
保留回复、标记和全文历史，但不再进入当前评分。

## 运行

```bash
go test ./...
go test -race ./...
go vet ./...
go run ./cmd/peerreview -dir data demo
go run ./cmd/peerreview -dir data report
```

`demo` 使用固定本地时钟和确定性 mock，不访问网络。它会重建 `data/` 中的六份 JSON
证据，并逐条打印 `[PASS]` 不变量。当前演示结果为：

```text
countedAssignments=3  workScore=4.33  expiredRetained=4
```

## 需求与实现对照

| 需求要点 | 实现位置与行为 |
| --- | --- |
| 作品更新后旧段落评论可能评错内容 | `internal/anchor` 以 `anchorId + contentHash` 表示评论锚点；`internal/peer/revision.go` 逐条复核评论，段落改写判 `content_changed`，删除判 `paragraph_removed`，未变化段落保持 `valid` |
| 同一评审者重复收到任务合并为一份 | `Service.Assign` 以 `(workId, reviewerId, round)` 查已有任务；重复请求返回同一 assignment（必要时重新激活历史任务），不新增任务或评分记录 |
| 转交必须确认作品版本 | `Service.Transfer` 强制 `confirmVersion == 当前版本`，旧版本确认返回 `ErrVersionMismatch`，被拒尝试同样留痕；成功转交逐段保存当前锚点、丢弃段和重锚段 |
| 已过期评论保留历史但不再计分 | 过期只改 `Review.status` 并写 `ExpiryInfo`，正文、分数、回复、标记全部保留；`refreshScores` 按过期评论 ID 排除其分数 |
| 本地 mock 生成相仿评论 | `internal/mock` 为每个段落提供两种措辞相近的确定性评论；`CommentSet` 可重复生成完全相同的结果 |
| 转交锚点、过期判断与评分历史留在 JSON | `data/transfer_anchors.json`、`data/expiry_decisions.json`、`data/score_history.json` 每轮由同一份状态重建 |
| 匿名关系与修改锚点共同维护 | `data/identity_anchors.json` 在同一文件中保存匿名链接、任务锚点与每条评论的修订锚点，并随主状态事务一起重建 |
| 回复、标记与过期处理 | 评论支持多条 `reply`（可带 parentId）和多条 `flag`；过期评论仍可追加回复，历史不会消失 |
| 重复分配不能形成多份评分 | 一个 assignment 最多产生一条当前计分记录；同一评论重复提交是更新而非新增；同一 reviewer 的重复任务合并，不会形成第二份评分 |

## 演示剧情

1. 评审者 A 连续两次收到同一 v1 任务：返回同一个 `A-*` assignment，活跃任务数仍为 1。
2. 评审者 A/B 分别对 `p-intro`、`p-analysis`、`p-conclusion` 提交评分和相仿评论。
3. 评审者 B 给 A 的评论追加回复与 `needs_citation` 标记。
4. 作品发布 v2：`p-intro` 不变、`p-analysis` 改写、`p-conclusion` 删除并新增 `p-case`。
5. 复核 6 条评论：2 条保持有效，4 条过期；过期评论仍保留正文、回复和标记。
6. 用 `confirmVersion=1` 转交已更新任务被拒绝；用 `confirmVersion=2` 成功，记录 2 个当前锚点、1 个丢弃锚点和 1 个重锚点。
7. 旧 assignment 中的有效评论仍各计一次，过期评论不计；评审者 C 对新锚点评分后，作品分为三份任务平均 `4.33`。

## JSON 文件

| 文件 | 内容 |
| --- | --- |
| `data/state.json` | 权威状态：作品全部修订、assignment、review/reply/flag、匿名链接、转交、过期决定、评分历史与事件 |
| `data/transfer_anchors.json` | 每次转交（含被拒尝试）的确认版本、当前版本、原因、锚点快照、丢弃/重锚锚点、脱离的旧评论 ID |
| `data/expiry_decisions.json` | 每次换版逐条记录的 `valid/expired`、原因、旧/新哈希、检查版本 |
| `data/score_history.json` | 每个 assignment 每次评分变化的历史，含计入/过期评论 ID、是否计分和原因 |
| `data/identity_anchors.json` | 匿名链接（别名到 reviewer 的后台映射）、每份任务的修改锚点与每条评论锚点并列保存 |
| `data/report.json` | 对外报告；仅显示匿名别名，不包含 reviewer ID |

所有 JSON 采用同目录临时文件写完、同步后原子替换。`state.json` 是唯一权威来源；
其余审计文件在每次 `Save` 时从同一份状态重建，避免锚点、匿名关系和评分历史分叉。

## CLI

根参数 `-dir` 默认是 `data`，放在命令前后均可。

```bash
go run ./cmd/peerreview -dir data init
go run ./cmd/peerreview -dir data assign -work work-city-walk -reviewer reviewer-lin
go run ./cmd/peerreview -dir data review -assignment A-... -anchor p-intro -score 5 -body "..."
go run ./cmd/peerreview -dir data reply -review R-... -reviewer reviewer-bao -body "..."
go run ./cmd/peerreview -dir data flag -review R-... -reviewer reviewer-bao -kind needs_citation -note "..."
go run ./cmd/peerreview -dir data revise -work work-city-walk -mock v2
go run ./cmd/peerreview -dir data transfer -assignment A-... -to reviewer-wu -confirm-version 2
go run ./cmd/peerreview -dir data scores
go run ./cmd/peerreview -dir data report
```

`revise` 也接受 `-paragraphs file.json`，文件为 `[{"anchorId":"...","text":"..."}]`。
`transfer` 的 `-confirm-version` 是必填语义参数；不匹配当前版本即失败。

## 代码结构

- `internal/domain`：作品修订、锚点、assignment、review/reply/flag、转交、评分历史。
- `internal/anchor`：段落索引、内容哈希快照、修订差异与失效锚点判断。
- `internal/mock`：确定性的 v1/v2 作品与相仿评论生成器。
- `internal/peer`：分配去重、评论/回复/标记、换版过期、转交确认、评分汇总与匿名报告。
- `internal/store`：主状态及四份审计视图的原子 JSON 持久化。
- `cmd/peerreview`：CLI 与端到端演示。

## 评分规则

- 每条有效评论按 1–5 分记录；过期评论不参与平均。
- 每个 assignment 先对自身有效评论取平均，再以 assignment 为权重计入作品分。
- 同一 reviewer 的重复分配只对应一个 assignment，因此不会形成第二份评分。
- 转交后的旧 assignment 保留全部评论与评分记录；其中锚点仍有效的评论继续各计一次，
  过期评论排除，新 assignment 的评论另计一次。重复投递给同一 reviewer 的任务只会合并，
  不会形成第二份评分。
- 全部评论都过期时，该 assignment 最新记录为
  `counted=false / reason=all_reviews_expired`。

## 测试覆盖

`go test ./...` 覆盖：未变化锚点保持有效、改写/删除锚点过期、过期评论保留回复和标记、
重复分配合并、重复评论不新增评分、转交版本校验与锚点快照、被拒转交留痕、转交目标去重、
匿名别名稳定、报告不泄漏 reviewer ID、JSON 审计文件内容与重启后读回。
