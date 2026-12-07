# 20261208

## 课程材料翻译校对工作流（Go 1.24，仅标准库）

围绕“已锁定术语不能被下一轮批量校对悄悄改掉”的端到端实现，覆盖多义词、源文
段落删除、术语锚点持久化与人工回退。

### 运行

```bash
go test ./...              # 单元测试（含 -race 检测）
go run ./cmd/coursetrans   # 端到端演示，JSON 输出到 ./data
```

### 需求与实现对照

- 锁定术语受保护：`Glossary` 保存术语锚点，`Proofread` 的解析器对锁定词直接返回
  锚定译法，只有未锁定多义词按校对轮次换义项（`render.go`、`glossary.go`）。
- 本地 mock：`mockdata/v1.tsv`、`mockdata/v2.tsv` 通过 `//go:embed` 内嵌，包含
  多义词 `bank`（银行/河岸）、`spring`（春天/弹簧/泉水）以及被删除的测验段落 `a4`。
- 锚点与回退分别落盘：`data/term_anchors.json` 保存术语锚点，
  `data/rollback_results.json` 单独追加每次人工回退结果（`RollbackAndRecord`）。
- 删除段落失配：LCS 差异把消失的锚点标记为 `removed`，对应译文保留但状态置为
  `mismatched`，不会被后续校对轮次重写（`diff.go`、`workflow.go`）。
- 已发布测验保留旧答案：`ReconcilePublished` 只标记 `source_deleted`，答案仍冻结在
  发布时的版本（`quiz.go`）。
- 人工回退：每次锁定前把上一组锚点压入历史栈，`Rollback` 深拷贝恢复上一组锁定译法。
- 段落锚点连接原文与译文：`AnchorTable` 以 `anchor_id` 为键，`Segment` 记录源文
  SHA-256 指纹、译文与状态。
- 只选中受影响内容：`DiffRevisions` 用标准库实现的 LCS 对比两个修订，未变化锚点
  不产生任何变更，只有 added/removed/modified 段落进入重译。
- 例题与测验共用版本：版本号挂在 `CourseMaterial` 上，同一次修订的例题、测验、课文
  共享 `Version`。

### 模块布局

- `anchor.go`：段落/译文模型与锚点表
- `glossary.go`、`rollback.go`：多义词词典、术语锚点、回退历史与 JSON 持久化
- `diff.go`：LCS 修订差异（纯标准库）
- `render.go`：词边界术语替换、翻译与批量校对
- `quiz.go`：已发布测验的失配标记与答案保留
- `workflow.go`：翻译、应用修订、校对轮次的编排
- `mock.go`、`mockdata/`：内嵌 mock 数据
- `cmd/coursetrans/main.go`：端到端 CLI 演示
