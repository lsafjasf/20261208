# 20261208

Repository initialized for 20261208.

## 证据覆盖台账（evidenceledger）

仅依赖 Go 1.24 标准库的命令行服务，用于在条款/章节/附件证据版本与覆盖指标之间建立映射，并跟踪缺口关闭。

### 业务规则

- 条款通过指标与章节、附件证据建立映射；同一指标多处证据分别记录各自的章节关系。
- 主张只出现在摘要里、找不到具体章节或附件时，不算有证据，指标停留在 `pending`（待补）。
- 附件版本替换后，旧版本与旧证据引用保留在 JSON 中，但评估时标记为 `attachment_version_stale`，不计入覆盖。
- 证据齐备只代表可评审；负责人 `confirmed=true` 签核后缺口才 `closed`，未确认前缺口保持 `open`。
- 已确认缺口的签核依据若随附件替换失效，缺口自动重新打开待补。
- 评审意见由本地确定性 mock 生成，不访问网络；附件清单与每次签核依据都按 JSON 文件保留版本。

### 目录结构

- `internal/domain`：条款、指标、主张、章节、附件版本、证据引用、签核等模型。
- `internal/coverage`：覆盖评估纯函数，输出有效证据、失效引用、缺口原因与重开原因。
- `internal/attachment`：附件版本替换与附件清单版本快照。
- `internal/signoff`：负责人签核校验，依据必须为当前有效证据引用。
- `internal/review`：本地 mock 评审意见生成。
- `internal/store`：`registry.json`、`attachments/manifest.json`、`signoffs/*.json`、`coverage-report.json` 持久化。
- `internal/seed`：覆盖四类典型状态的演示数据。

### 使用方式

```bash
go test ./...
go run . -dir data init
go run . -dir data evaluate
go run . -dir data review
go run . -dir data replace-attachment -att att-policy -version v2 -content "..." -reason "年度更新"
go run . -dir data signoff -metric m-access -owner 张敏 -decision approved \
  -reason "复核通过" -basis ev-1,ev-6 -confirmed=true
go run . -dir data manifest
```

数据目录中的版本化文件：

- `registry.json`：完整台账（含被替换的附件版本和失效旧引用，不删除）。
- `attachments/manifest.json`：附件清单每次变更的版本快照。
- `signoffs/<signoff-id>.json`：每次签核的依据、结论与确认状态。
- `coverage-report.json`：最近一次覆盖评估结果。
