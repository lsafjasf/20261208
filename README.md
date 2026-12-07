# 会议决定依赖链工具（decisionchain）

Go 1.24、仅标准库实现的本地会议纪要治理工具。它把发言、候选讨论、正式决定、批准证据、行动、人工调整和撤销记录组织成 JSON 依赖图，避免纪要只按发言顺序罗列；后续撤销一个决定时，可沿依赖链重算哪些行动应停止、复核或标记为陈旧完成。

## 需求落地

- **按依赖链组织纪要**：`report` 与 `minutes` 以决定为根聚合确认发言、批准证据、上下游决定、替代关系和行动，而不是按会议发言顺序代替因果关系。
- **撤销影响可传播**：`impact` 从 `links.json` 的 `decision_depends_decision` 反向遍历下游决定，再经 `action_implements_decision` 找到行动；已完成项保留为 `stale_completed`，直接受撤销影响的未完成行动为 `stop`，经依据失效下游决定授权的行动为 `review_required`。
- **确认前不升级为决定**：候选必须有 `confirmation`、确认人、确认时间、包含“明确确认”的说明、来源发言和批准证据连接；校验器会检查候选/决定双向关联以及 `decision_from_utterance`、`decision_supported_by_evidence` 边与确认字段一致。
- **负责人与截止依据可追溯**：每个行动保留 `owner`、`dueAt`、`dueBasis`、`dueBasisEvidenceIds` 和历史；`action_deadline_basis_evidence` 边把截止依据连接到证据 JSON。
- **人工调整留痕**：`adjust action` 不覆盖审计链，而是追加 `adjustments.json`、`changes.json`、行动历史和可选证据连接；旧值仍保留在调整记录中。
- **撤销保留原链**：撤销只新增 `revocations.json` 记录和 `decision_replaces_decision` 边；旧决定、旧发言、旧证据、旧行动和旧链接均不删除，报告同时展示旧链与替代链。
- **重叠讨论本地 mock 演练**：`mock overlap` 使用固定种子和三个确定性边界用例计算时间交集，断言两条重叠发言独立保留、不合并、不自动升级为决定；无网络、无随机。
- **JSON 文件连接关系**：种子位于 `artifacts/demo-data/`，包含 3 场会议、15 条发言、4 个候选、4 个决定、4 份证据、6 个行动、35 条链接、3 条人工调整、1 条撤销和 31 条变更。既有黄金报告为 `artifacts/demo-data/report.json`。

## 快速开始

```sh
go test -count=1 ./...
go vet ./...
bash scripts/demo.sh
make race
```

一键演示会运行格式化、 vet、测试，生成 `artifacts/decisionchain/` 下的校验、报告、mock、影响分析和 Markdown 纪要，并在系统临时副本上验证人工调整闭环；不会改写 `artifacts/demo-data/` 种子。

也可以构建二进制：

```sh
make build
./bin/decisionchain validate -dir artifacts/demo-data
./bin/decisionchain report -dir artifacts/demo-data -out /tmp/report.json
./bin/decisionchain mock overlap -dir artifacts/demo-data -out /tmp/overlap-drill.json
./bin/decisionchain impact -dir artifacts/demo-data -decision DEC-FREEZE-01 -out /tmp/impact.json
./bin/decisionchain minutes -dir artifacts/demo-data -out /tmp/minutes.md
```

## 命令一览

| 命令 | 作用 |
| --- | --- |
| `validate -dir D [-out F] [-json]` | 校验 ID、JSON 引用、确认闭环、证据连接、重叠区间、调整审计和撤销传播；有 error 时退出码 `1`。 |
| `report -dir D [-out F]` | 构建按决定 ID 排序的完整依赖链报告；不带 `-out` 时输出 JSON。 |
| `mock overlap -dir D [-out F]` | 运行本地确定性重叠发言演练并输出断言结果。 |
| `impact -dir D [-decision ID | -revocation ID] [-out F]` | 只读重算撤销影响，并与撤销 JSON 中登记的处置清单核对。 |
| `minutes -dir D [-out F]` | 生成中文 Markdown 依赖链会议纪要；不带 `-out` 时输出到 stdout。 |
| `adjust action -dir D -action ACT -field dueAt|dueBasis -value V -actor A -reason R -basis B [-evidence EV] [-id ID] [-at TS]` | 追加人工调整、变更、行动历史和可选证据边，原子写回 JSON。 |

人工调整示例（建议先复制数据目录）：

```sh
cp -R artifacts/demo-data /tmp/dc-copy
go run ./cmd/decisionchain adjust action \
  -dir /tmp/dc-copy \
  -action ACT-API-02 \
  -field dueBasis \
  -value "灰度批次 GR-02 计划截止 2026-12-15；批准依据 EV-GRAY-05" \
  -actor 周敏 \
  -reason "截止依据从迁移批次切换为灰度批准" \
  -basis "MTG-2026-12-07 U-DISC-12；EV-GRAY-05" \
  -evidence EV-GRAY-05 \
  -id ADJ-MANUAL-001 \
  -at 2026-12-07T14:11:00+08:00
go run ./cmd/decisionchain validate -dir /tmp/dc-copy
```

## JSON 关系契约

所有文件使用 `{"schema":"decisionchain/v1","items":[...]}` 信封。核心边类型位于 `links.json`：

- `candidate_from_utterance`：临时讨论归纳为候选，但不自动成为决定。
- `decision_from_utterance`：正式确认所依据的发言，必须与 `confirmation.sourceUtteranceIds` 对齐。
- `decision_supported_by_evidence`：决定的批准依据连接到 `evidence.json`。
- `decision_depends_decision`：决定之间的依赖，例如 `DEC-DOC-02 -> DEC-FREEZE-01`。
- `decision_replaces_decision`：新决定替代旧决定，例如 `DEC-GRAY-03 -> DEC-FREEZE-01`；旧边和旧节点保留。
- `action_implements_decision`：行动授权链，是撤销传播到行动的主要路径。
- `action_deadline_basis_evidence`：行动负责人的截止时间依据连接到证据；人工切换依据时可追加新边，旧边不删除。

种子场景中的关键结论：

- `U-DISC-06` 是 2026-11-24 的临时提议，当时只形成 `CAND-TRACE-01`；直到 2026-12-01 `U-DISC-08` 明确确认后才生成 `DEC-TRACE-01`。
- `U-DISC-04` 与 `U-DISC-05` 有 90 秒重叠，两条发言分别保留，mock 演练确认它们不触发决定升级。
- `REV-20261208T090000-0063` 撤销 `DEC-FREEZE-01`，由 `DEC-GRAY-03` 替代；重算结果为停止 `ACT-API-01`、`ACT-API-02`，复核 `ACT-DOC-01`、`ACT-REL-01`，`ACT-API-03` 保留完成记录并标记陈旧完成，`DEC-DOC-02` 变为 `basis_lost`。
- `ACT-API-02` 的截止时间和依据经 `ADJ-...-0056/0058/0061` 人工调整到灰度批次，同时保留旧迁移依据和新增 `EV-GRAY-05` 连接。

## 目录结构

- `go.mod`：声明 `go 1.24`，无第三方依赖。
- `cmd/decisionchain/main.go`：可执行入口。
- `cli.go`、`cli_commands.go`、`cli_impact.go`、`cli_adjust.go`：自研 flag 解析和命令分发。
- `model.go`：与 JSON 文件对齐的领域模型。
- `store.go`、`store_save.go`：JSON 装载、原子写出和整库保存。
- `index.go`：稳定 ID 索引与出入边遍历。
- `overlap.go`：RFC3339 区间解析和重叠检测。
- `impact.go`：决定依赖传播、行动处置分类和撤销影响重算。
- `validation.go`、`validate_ids_links.go`、`validate_entities.go`、`validate_governance.go`、`validate_revocation.go`：完整性与治理规则校验。
- `report.go`、`render_text.go`、`render_markdown.go`、`render_markdown_parts.go`：链式报告和中文输出。
- `mock.go`：确定性重叠讨论 mock 演练。
- `adjust.go`：人工调整审计与 JSON 变更。
- `*_test.go`：种子黄金图、边界重叠、确定性、CLI 产物、调整往返和非法数据拒绝测试。
- `scripts/demo.sh`、`Makefile`：一键演示和常用开发目标。
- `artifacts/demo-data/`：题目种子 JSON 与参考报告。
- `artifacts/decisionchain/`：本次运行生成的校验、报告、mock、影响分析和 Markdown 产物。

## 验证结果

当前环境已执行并通过：

```sh
gofmt -l $(find . -name '*.go' -not -path './.git/*')
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
bash scripts/demo.sh
```

种子校验结果为 `error=0 warning=0 issueCount=0`，计数与 `artifacts/demo-data/report.json` 一致：会议 3、发言 15、候选 4、决定 4、证据 4、行动 6、链接 35、人工调整 3、撤销 1、变更 31、重叠 1。测试还固定了链顺序、来源发言顺序、行动分组、替代/依赖关系、90 秒重叠和撤销处置集合。
