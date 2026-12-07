# 20261208

## fieldmap — 字段语义别名、表结构版本与人工确认闸门

使用 Go 1.24 标准库实现的本地字段映射工作台。Mock 中安排了缩写 `gmv`、展开名
`gross_merchandise_value`、语义别名，以及跨表同名词 `amount` / `order_id`。
候选匹配、人工确认成败、分离决定、查询审计和分母去向都持续保存在 JSON 文件中。

### 运行与验证

```bash
go test ./...
go vet ./...
go run ./cmd/fieldmap
```

不带子命令时运行完整演示，生成：

- `artifacts/field_mapping_ledger.json`：账本、候选、映射历史、指标路由和查询审计。
- `artifacts/field_mapping_report.json`：旧标识拆分、阻断查询、最终合并查询和统计摘要。

也可以分步操作同一个账本：

```bash
go run ./cmd/fieldmap scan -state artifacts/field_mapping_ledger.json

go run ./cmd/fieldmap confirm \
  -state artifacts/field_mapping_ledger.json \
  -candidate cand-07a8879c3efe \
  -reviewer analyst \
  -meaning gross_merchandise_value \
  -unit CNY_yuan \
  -grain order \
  -note "gmv 是展开字段的缩写别名"

go run ./cmd/fieldmap separate \
  -state artifacts/field_mapping_ledger.json \
  -candidate cand-8093751244b1 \
  -reviewer analyst \
  -reason "order_items.amount 与 payments.amount 的含义和粒度不同"

go run ./cmd/fieldmap query \
  -state artifacts/field_mapping_ledger.json \
  -metric avg_order_gmv

go run ./cmd/fieldmap status -state artifacts/field_mapping_ledger.json
```

`query` 在确认前返回退出码 `3` 并输出阻断 JSON；确认维度不满足时 `confirm` 返回
退出码 `2`，但失败尝试仍会写入账本。

### 规则落地

- 字段身份始终使用 `表名@表结构版本.字段名`；跨表同名字段拥有不同限定键，不会按裸名合并。
- 匹配器只根据规范化名称、别名交集、缩写展开和词典同义词生成候选；候选永远不是已启用映射。
- 人工确认必须同时提交并核对 `meaning`、`unit`、`grain`；复核值与源字段、目标字段任一不一致，或源/目标维度不一致，都会拒绝确认并保留失败记录。
- 跨表同名物理字段即使名称相同也保持限定身份；本演示中的 `amount` 因含义和粒度不同，先触发确认闸门，再由人工标记 `separated`。
- 下游指标路由同时要求分子映射和分母映射均为 `confirmed`，查询时重新校验三维闸门；确认前 `avg_order_gmv` 被阻断并写入 `queryAudit`。
- 旧标识视图把 `orders@orders-v1.gmv` 的 `600` 与 `orders@orders-v2.gross_merchandise_value` 的 `1000` 显示为两个物理指标；确认后按同一语义合并为 `1600`。
- 分母 `order_identifier` 通过 `orders-v1.order_id -> orders-v2.order_key` 映射按去重订单计数，旧版 `3` 个、新版 `2` 个，合计分母 `5`；最终 `1600 / 5 = 320 CNY_yuan/order`。
- 分母去向持久化在账本 `metricRoutes[].denominatorMappingIds`，查询结果还包含每个分子/分母字段的贡献、行数和去重数。
- 账本使用临时文件加原子重命名写入；重新加载后映射状态、失败历史、路由启用状态和审计记录均可恢复。

### Mock 场景

| 场景 | 字段对应 | 结论 |
| --- | --- | --- |
| 缩写与改名 | `orders-v1.gmv` → `orders-v2.gross_merchandise_value` | 单位误填 `CNY_fen` 的确认失败；三维均为 `gross_merchandise_value/CNY_yuan/order` 后确认 |
| 分母换名 | `orders-v1.order_id` → `orders-v2.order_key` | 含义、单位、粒度一致，确认后分母跨版本去重 |
| 跨表同名词 | `order_items-v1.amount` → `payments-v1.amount` | 含义 `item_line_amount` vs `payment_received_amount`、粒度 `order_item` vs `payment`，保持分离 |
| 跨表同名键 | 多张表的 `order_id` | 作为不同表的限定字段分别记录 `separated`，不参与裸名合并 |

### 代码结构

- `internal/fieldmap`：核心类型、候选匹配、确认闸门、原子 JSON 账本、查询聚合与旧标识拆分。
- `internal/mockdata`：确定性 schema 版本、缩写/同义词词典、样本行、指标路由和人工复核输入。
- `internal/demo`：端到端生命周期编排及报告结构。
- `cmd/fieldmap`：`demo`、`scan`、`confirm`、`separate`、`query`、`status` CLI。
- `internal/fieldmap/*_test.go`、`internal/demo/demo_test.go`、`cmd/fieldmap/main_test.go`：规则、持久化和 CLI 闸门测试。
