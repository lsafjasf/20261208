# 图纸问答证据校验（drawingqa）

图纸更新后，历史答案若仍引用旧图号、旧修订或旧坐标，即使文字看起来相似也不得继续采信。
本项目用本地 JSON mock 回放旧标注，按「项目 + 专业 + 修订号」三元组交叉过滤证据，
并把专业过滤结果与修订坐标在同一份 JSON 报告中并列追溯。仅使用 Go 1.24 标准库。

## 核心规则

- 证据限定：`项目ID + 专业 + 图号 + 修订号` 共同限定，跨项目直接隔离（`internal/mockstore/store.go`）。
- 禁止近似复用：图号必须精确匹配（`A101` 不会命中 `A-101`）；共享项目空间内跨专业、
  跨修订的相似标注只进入 `rejected` 清单并写明原因，不静默复用（`internal/verify/query.go`）。
- 图纸替换失效：替换事件命中的旧修订问答判 `失效`，旧坐标标注来源一并记录；
  替换只让相关问答失效，其他专业问答不受影响（`internal/verify/citation.go`）。
- 坐标漂移：修订号正确但现行图纸找不到原坐标/轴线时判 `证据过期`，并并列追溯同专业相似标注。
- 可追溯：每条结论带 `codeLoc`（标准库 `runtime.Caller` 输出的源码文件:行号）与 `source`（mock JSON 来源）。
- 本地回放：数据读取经 Go 1.24 `os.Root` 沙箱化（`internal/mockstore/root.go`），无外部服务、无第三方依赖。

## 目录

- `cmd/drawingqa`：命令行入口。
- `internal/model`：图纸、标注、替换事件、问答与引用的领域模型。
- `internal/mockstore`：本地 JSON mock 回放、精确过滤与相似键。
- `internal/verify`：交叉过滤查询、替换失效与坐标漂移判定。
- `internal/report`：过滤结果 + 修订坐标并列的 JSON 追溯报告。
- `internal/loc`：标准库运行时代码定位。
- `data/mock`：项目空间、各修订标注快照与历史问答档案。

## 运行

```bash
go test ./...
go run ./cmd/drawingqa -data data/mock -out artifacts/verification_report.json
```

报告 `artifacts/verification_report.json` 包含：

- `disciplineFilters`：每个专业现行修订的采纳/拒绝明细（含拒绝原因与代码定位）。
- `coordRevisionTrace`：引用旧坐标与现行修订坐标的并列追溯。
- `qaVerdicts`：每条问答的 `可采信 / 证据过期 / 失效` 结论与逐条引用判定。
- `traceLog`：带时间戳、源码位置与数据来源的判定事件流。

## Mock 场景（P-2026-018 云岸科创中心）

| 问答 | 场景 | 结论 |
| --- | --- | --- |
| QA-01 | 引用已替换的建筑 R1 旧坐标 | 失效 |
| QA-02 | 建筑 R2 现行标注精确命中 | 可采信 |
| QA-03 | 结构 R1 未换版精确命中 | 可采信 |
| QA-04 | 引用已替换的电气 R1 | 失效 |
| QA-05 | 建筑专业问答借用电气图号 | 失效（专业交叉过滤） |
| QA-06 | 修订号正确但坐标已漂移 | 证据过期 |
