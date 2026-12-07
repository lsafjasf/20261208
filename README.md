# coverchain：需求撤回下的稳定标识链路覆盖核查

需求、设计、任务、测试四个阶段用稳定标识（`REQ-*` / `DSN-*` / `TSK-*` / `TST-*`）和带关系的链接串成追溯链。需求被撤回后，下游设计/任务/测试的原始状态仍可能是 `completed`/`passed`，直接统计会把陈旧完成当成真实覆盖。本工具用 Go 1.24 标准库读取本地 mock 工程，检查孤立项、冲突链接和人工豁免，按撤回口径重算生效状态与覆盖率，并把撤回链路、豁免依据分别写入 JSON 文件。

## 运行

```bash
go run ./cmd/coverchain            # 默认读取 testdata/project，写出 artifacts/
go run ./cmd/coverchain -data testdata/project -out artifacts -generated-at 2026-12-08T02:00:00Z
go run ./cmd/coverchain -strict   # 存在 error 级发现时以退出码 1 结束
go test ./...                      # 契约测试 + 通用规则合成夹具测试
```

仅依赖 Go 标准库（`encoding/json`、`flag`、`os`、`path/filepath`、`fmt`、`math`、`sort`、`strings`），`go.mod` 声明 `go 1.24`，已用 Go 1.24.4 与 Go 1.27 验证构建和测试。

## 本地 mock 数据（`testdata/project/`）

- `items.json`：36 个稳定标识项，字段 `id/stage/title/status/root/parentId`；`stage` 为 `requirement|design|task|test`，`root:true` 标记六个需求根。
- `links.json`：33 条链接，字段 `id/from/to/relation`；关系包括 `derives`、`decomposes`、`implements`、`verifies`、`supersedes`。
- `withdrawals.json`：撤回记录（本例 `WD-20261208-001` 撤回父需求 `REQ-REFUND`，其下拆有 `REQ-REFUND-S1/S2` 两条子项）。
- `exemptions.json`：人工豁免原始单据，`remainingCoverageBasis` 必须写明剩余覆盖依据，`evidenceIds` 必须是存在的稳定标识。

近似需求（`REQ-APPROX-REPORT`，状态 `approximate`）没有下游链接，先留在本地 mock 中按 `approximate` 口径呈现，不参与覆盖分子。

## 检查规则

- 断链 `broken_link`：链接端点稳定标识不存在（如 `L-C3` 指向不存在的 `TST-SEARCH-INDEX`）。断链不进入传播图，只影响其所在链路。
- 链接冲突：同一有向端点上关系冲突的重复链接 `conflict_duplicate_link`（保留文件首条 `L-C1`，`L-C6` 不参与传播）；`verifies` 等正向关系逆阶段连接 `conflict_reversed_link`（`L-C7` 为 test→task）；有效图成环 `conflict_cycle`（`L-E1/L-E2`，回边 `L-E2` 记为闭合边且不参与传播）。
- 孤立项 `orphan_item`：通过有效链接的无向连通分量追溯不到任何需求根（`DSN/TSK/TST-SEARCH-RANK` 组成 `ORPHAN-1`），其完成不计入真实覆盖。
- 人工豁免：`remainingCoverageBasis` 为空报 `exemption_missing_basis`；证据标识不存在报 `exemption_unknown_evidence`；两者都满足才 `valid`。只有“有效且证据健康、目标是已撤回根”的豁免才抵补覆盖（`EXM-20261208-001` 抵补 `REQ-REFUND`；`EXM-20261208-002` 无效，不能保留 `TSK-SEARCH-INDEX` 的完成）。

## 撤回与覆盖口径

- 撤回父需求后，枚举父需求到叶节点的全部路径作为撤回链路；父需求与子项的生效状态为 `paused`。
- 链路上原始已完成（`completed/passed`）的下游项标记为 `stale_completed`，不再计入真实覆盖；未完成项（`in_progress/todo/planned`）标记为 `paused`，链路处置为 `paused_unfinished`；全部完成的链路处置为 `stale_fully_completed`。父项拆成多条子项时，两条子项下的所有未完成链路都会暂停。
- 部分链接失效只让对应路径 `verified:false` 并挂 `brokenLinkIds`，同一根下的健康路径仍算覆盖（`REQ-SEARCH` 因此为 `partial` 而非整体失效）。
- 指标：原始下游完成 23；有效可追溯完成 14；撤回下陈旧完成 6；孤儿完成 3（`14+6+3=23`）。根状态分布 `covered=2`（`REQ-POINTS`、`REQ-AFTERSALE`）、`partial=1`、`conflicted=1`、`approximate=1`、`withdrawn_exempted=1`。`coveragePercent=2/6=33.3`；计入有效撤回豁免后 `adjustedCoveragePercent=3/6=50`。

## 输出（`artifacts/`）

- `link_checks.json`：汇总指标 `summary` 与按固定顺序排列的 9 条 `findings`。
- `withdrawal_chains.json`：撤回记录与 4 条撤回链路（含每节点 `rawStatus/effectiveState`、`unfinishedIds`、`disposition`）。
- `exemptions.json`：豁免单据加 `valid`、`evidenceHealthy`、`validationIssues`。
- `coverage_report.json`：主报告，含发现、孤儿分量、六个 `rootReports`（路径、归集的问题码/豁免/断链、撤回与陈旧/暂停清单）、撤回链路、豁免与全部指标。

报告时间戳默认使用固定场景时钟 `2026-12-08T02:00:00Z`，保证同一份 mock 的输出可复现；可用 `-generated-at` 覆盖。`artifacts/result.json`、`artifacts/workspace.json` 与 `trace.jsonl` 由评测平台维护，本工具不读写。

## 代码布局

- `cmd/coverchain/main.go`：命令行入口与摘要输出。
- `internal/coverchain/model.go`：输入类型与 JSON 加载、校验。
- `internal/coverchain/analyze.go`：索引、断链/重复/反向检查、活跃图。
- `internal/coverchain/graph_checks.go`：成环、孤儿分量、豁免校验。
- `internal/coverchain/coverage.go`：路径枚举、撤回链路、根状态归集。
- `internal/coverchain/metrics.go`：指标与四份文档组装；`write.go`：JSON 落盘。
- `internal/coverchain/*_test.go`：复刻本 mock 全部期望数字与文案的契约测试，以及不依赖该数据的通用规则合成测试。
