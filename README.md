# Go 1.24 标准库事实锚点课

`courseanchor` 是一个仅使用 Go 1.24 标准库的确定性示例，用来锁定课程原文、生成不同阅读难度的本地 mock 改写，并在人工逐段确认后保存版本。

核心约束：

- 原文片段、术语、数字、代码和引用锚点写入 `course.json`，并由规范 JSON 的 SHA-256 锁定。
- 入门级、标准级、进阶级改写并列展示原版；所有数字、引用标记和统一术语解释必须与锁定原文一致。
- 机器只能证明锚点 token 一致，语义状态固定记录为 `not_proven`；无法证明时强制回退到 `manual_segment_review`。
- 每个候选都保留 `source_segment_id → candidate_segment_id` 映射；元素、术语和引用均指向原始锚点。
- 批准保存必须同时满足锚点校验通过和全部段落人工确认；缺一段也会退回逐段校对。
- `reviews.json` 记录审核决定、阻断段落和人工检查项；`versions/*.json` 保存选定版本；`current.json` 指向当前版本。

## 快速开始

```sh
go test ./...
go run ./cmd/courseanchor demo
```

成功时关键输出：

```text
lock=<sha256>
candidates=3 anchor_passed=true semantic=not_proven
manual_gate=manual_segment_review returned=1 saved=ver-...-standard-<hash>
```

Demo 使用固定时间线，可重复生成相同锁、版本 ID 和内容哈希。

## 产物

- `artifacts/courseanchor/course.json`：锁定课程包、片段、锚点和统一术语表。
- `artifacts/courseanchor/candidates.json`：三种阅读难度候选，含词表指纹、原段映射、保留 token 和改写规则。
- `artifacts/courseanchor/anchor-report.json`：逐候选、逐段的数字/代码/引用锚点与术语一致性报告。
- `artifacts/courseanchor/reviews.json`：人工审核决定；入门级示例因 `seg-os-root` 语义无法确认而退回校对。
- `artifacts/courseanchor/comparison.md` / `comparison.html`：原版与改写版并列展示。
- `artifacts/courseanchor/versions/*.json`：人工批准的完整版本（锁定原文、候选、锚点报告、审核记录）。
- `artifacts/courseanchor/current.json`：当前保存版本指针。
- `artifacts/courseanchor/review-template-standard.json`：待人工填写的逐段校对模板，默认全部为 `false`。

## Mock 场景

本地规则 mock 生成三个固定候选：

- `cand-beginner`（入门级，seed `40047`）：短句表达。
- `cand-standard`（标准级，seed `40048`）：保留技术密度并拆分长句。
- `cand-advanced`（进阶级，seed `40049`）：更紧凑的 API 边界表述。

三者共享同一术语字典和指纹。Demo 中入门级 `seg-os-root` 的人工记录为“含义未确认”，因此整个候选进入 `returned_for_segment_proofreading`；标准级五段全部确认，因而获准保存。

## 命令

```sh
go run ./cmd/courseanchor demo -out artifacts/courseanchor -reset
go run ./cmd/courseanchor build -out artifacts/courseanchor
go run ./cmd/courseanchor verify -out artifacts/courseanchor
cp artifacts/courseanchor/review-template-standard.json artifacts/courseanchor/segment-review.json
# 人工对照 comparison.md / comparison.html，逐段把 confirmed_meaning、anchors_checked、terms_checked 改为 true
go run ./cmd/courseanchor review -out artifacts/courseanchor \
  -candidate cand-standard -reviewer "课程编辑" -review-id review-standard-02 \
  -decision approved -segments artifacts/courseanchor/segment-review.json
go run ./cmd/courseanchor save -out artifacts/courseanchor -review review-standard-02
```

`review` 的 `-segments` 是逐段人工检查 JSON 数组，每项包含 `segment_id`、`confirmed_meaning`、`anchors_checked`、`terms_checked` 和 `note`。未提供或任一段未确认时，审核状态会退回 `returned_for_segment_proofreading`，无法保存。

## 代码结构

- `internal/courseanchor/course.go`、`course_anchors.go`：锁定课程事实、锚点与统一术语。
- `internal/courseanchor/lock.go`：规范 JSON、指纹与课程包校验。
- `internal/courseanchor/mock.go`、`mock_texts.go`：不同阅读难度的本地确定性改写。
- `internal/courseanchor/verify.go`：锚点、数字/引用集合和术语解释校验。
- `internal/courseanchor/review.go`：人工逐段闸门与批准条件。
- `internal/courseanchor/store.go`：版本、审核记录和当前指针的原子 JSON 持久化。
- `internal/courseanchor/render_md.go`、`render_html.go`：并列对照视图。
- `internal/courseanchor/demo.go`：端到端演示编排。

依赖保持为零，仅使用 Go 标准库。
