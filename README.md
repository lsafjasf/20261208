# 交接材料核验器（handoffcheck）

跨团队交接时，接收方容易把“文档被引用”误当成“材料完整”。本工具逐项核对
任务与文档的签收、权限、版本、生命周期、替代材料和缺口，并明确区分：

- 可以继续交接，但仍有待补项；
- 必须停下，补签收、补权限、补版本或补替代材料；
- 下线日期临近，待补项升级为阻塞。

实现只依赖 Go 1.24 标准库，不访问网络；附件检查由本地 mock 附件库完成。

## 快速开始

```bash
go run ./cmd/handoff \
  -scope examples/scope.json \
  -receipts examples/receipts.json \
  -replacements examples/replacements.json \
  -attachments examples/attachments.json \
  -now 2026-12-08
```

示例会输出 `overall_status=escalated`，退出码为 `1`，同时逐项列出待补材料、
缺口、缺失附件和升级原因。加 `-out report.json` 可写入文件，加 `-quiet`
可只保留 JSON 输出。

```bash
go test ./...
```

## 四个输入文件

四个文件的 `handoff_id` 必须一致；不一致会直接拒绝运行。

### `scope.json`：交接范围

每个任务和文档都是独立签收项，`kind` 只能是 `task` 或 `document`。

- `document`：必须提供 `version`、`lifecycle.state` 和读取范围 `access`。
  生命周期状态支持 `active`、`deprecated`、`sunsetting`、`retired`；
  `deprecated` / `sunsetting` 必须提供 `sunset_date`（`YYYY-MM-DD`）。
- `task`：通过 `documents` 引用交接范围内的文档，通过 `attachments` 引用附件。
- `access` 默认拒绝：只有 `public=true` 或接收方团队出现在 `allowed_teams`
  中才允许读取。

### `receipts.json`：逐项签收回执

- 任务和文档都必须有对应 `item_id` 的回执，且 `confirmed=true`。
- 文档回执用 `signed_version` 固定版本，必须等于当前文档版本。
- 任务回执用 `document_versions` 固定其依赖文档的版本；未固定会警示，
  固定了旧版本会阻塞。回执引用了任务范围之外的文档也会警示。
- 范围之外的 `item_id` 会进入 `orphan_receipts` 并产生 `receipt_orphan` 警示。

### `replacements.json`：替代材料与缺口

按源文档 ID 组织：

- `materials[].status` 为 `ready` 时视为可用；`draft`、`in_progress`、
  `pending`、`missing` 都视为未就绪。
- `gaps[].status` 为 `open` 且 `blocking=true` 时直接阻塞；
  非阻塞缺口会产生警示并保留待补。
- 需要替代材料但没有方案，或方案中没有任何材料，会阻塞。
- 范围之外的文档 ID 会进入 `orphan_replacements` 并产生
  `replacement_orphan` 警示。

### `attachments.json`：本地 mock 附件库

```json
{
  "attachments": [
    {"id": "ATT-SCHEMA", "name": "audit-schema-v2.sql", "ref": "mock://attachments/ATT-SCHEMA"}
  ]
}
```

交接项引用但 mock 库不存在的附件会记录为 `attachment_missing` 警示。
附件缺失默认不阻塞交接，但会使该项 `complete=false`。

## 判定规则

| 检查 | 结果 |
| --- | --- |
| 回执缺失、`confirmed=false`、同一事项重复回执 | 阻塞 |
| 接收方不在 ACL 且非 `public` | 阻塞 |
| 文档缺少版本、文档签收版本不一致、任务固定旧版本 | 阻塞 |
| 任务签收未固定依赖文档版本 | 警示 |
| 生命周期缺失、状态非法、`retired`、下线日期已过 | 阻塞 |
| `deprecated` / `sunsetting` 缺下线日期 | 阻塞 |
| 需要替代材料但无方案 | 阻塞 |
| 替代材料未就绪，或存在非阻塞未关闭缺口 | 保留待补 |
| 待补项距下线不超过 `-escalation-window` 天（默认 14） | 升级为阻塞 |
| 阻塞性缺口未关闭 | 阻塞 |
| mock 附件库缺少附件 | 警示 |
| 孤儿回执或孤儿替代材料关系 | 警示 |

## 输出与退出码

`overall_status` 取值：

- `ready`：全部就绪；
- `pending_supplement`：无阻塞，但存在待补项，允许继续；
- `blocked`：存在普通阻塞；
- `escalated`：存在临近下线升级的阻塞。

`can_proceed` 在 `ready` / `pending_supplement` 时为 `true`。
`complete` 只有在无待补、无阻塞且逐项无警示时才为 `true`。

退出码：

- `0`：可以继续（`ready` 或 `pending_supplement`）；
- `1`：不可继续（`blocked` 或 `escalated`）；
- `2`：参数或输入文件错误。

每个 `items[]` 条目都会输出 `status`、`findings`（稳定 `code`）、
`replacement_materials`、`gaps`、`attachments` 和 `pending_reason`，
便于把核验结果直接写进交接记录。

## 设计取舍

- 时间统一按 UTC 日期计算；`-now` 可固定日期，便于测试和复现。
- 权限默认拒绝，避免“范围里写了文档”被误当成“接收方能读”。
- 版本以签收回执为准；文档和任务分别固定，避免签收后文档漂移。
- 待补不是放行全部：只要替代材料未就绪，`complete` 始终为 `false`；
  下线窗口内则从“可继续”升级为“必须阻塞”。
- 本地 mock 附件库只认清单内附件，缺失即警示，不发起任何外部请求。
