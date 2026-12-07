# 20261208

## 跨来源连接行数审计（joinaudit）

跨来源连接遇到空键或一对多关系时，报表行数容易与事实不符。本工具用
Go 1.24 标准库（无第三方依赖）实现一条可审计的连接流水线：

1. **本地 mock**：双来源数据，只注入重复键与空键（外加未匹配键），
   权限、来源注册与异常连接规则均落盘为 JSON，且按原键存取、可复原。
2. **键画像**：统计总行数、去重键数、空键行数、重复键及每个键的重数。
3. **基数估计**：由两侧重数精确推导连接后点估计、预期倍数与统计区间，
   另设独立的倍数上限策略闸门。
4. **连接前后差异**：输出行数、倍数增量、逐重复键扇出、空键隔离、
   异常命中与守卫判定，全部写入 JSON 报告。
5. **可追溯样本**：一对多、异常标记、未匹配、空键隔离各取样本，
   每条输出行都带左右来源的 `record_id` 与原始连接键，并回查原记录验证。
6. **超区间暂停**：实际行数超出统计区间或倍数上限即暂停下游，
   产物只写入 `out/quarantined/`，进程退出码为 3。
7. **人工倍数认定**：审批记录包含可接受倍数、依据（rationale）、
   复核人（reviewer）、时间与可选过期时间，按连接 id 存入
   `config/approvals.json`，满足条件时才放行。

## 目录

- `internal/model`：来源、权限、异常规则、审批等模型
- `internal/store`：按原键存取的 JSON 文档存储（Put/Get 往返复原）
- `internal/mockgen`：mock 数据与配置生成（重复键、空键注入）
- `internal/ingest`：来源装载与字段级权限脱敏
- `internal/profile`：键画像与重数统计
- `internal/estimate`：基数估计、预期倍数与统计区间
- `internal/join`：连接引擎、空键隔离、异常规则、追溯引用
- `internal/guard`：统计区间 + 倍数上限双闸门与审批放行
- `internal/report`：连接前后差异报告与样本追溯校验
- `internal/pipeline`：端到端编排与产物落盘
- `scripts/demo.sh`：一键复现演示

## 快速开始

```bash
go test ./...            # 单元与端到端测试
./scripts/demo.sh        # 完整演示（可用参数指定 mock 根目录）
```

手动执行：

```bash
go run . init --root demo
go run . profile --root demo --source left_orders
go run . run --root demo --left left_orders --right right_customers --role analyst
go run . verify --root demo --join left_orders__right_customers__left
go run . run --root demo --left left_orders --right right_customers \
  --role analyst --cap 1.10            # 触发暂停，退出码 3
go run . approve --root demo --join left_orders__right_customers__left \
  --multiplier 1.20 --reason "..." --reviewer "risk:m.chen"
go run . approvals --root demo         # 查看留痕
```

## 关键口径

- 空键（`""`）不参与等值匹配，左侧空键行进入 `quarantined_rows.json`，
  右侧空键在画像中单独计数。
- 左连接输出 = 匹配扇出 `sum(l_k * r_k)` + 未匹配左行；
  内连接只保留匹配扇出。
- 守卫有两道独立闸门：统计区间（默认点估计 ±10%）与倍数上限
  （默认 1.5）。任一不过即 `HELD_DOWNSTREAM_PAUSED`。
- 审批只在未过期且 `accepted_multiplier >= 实际倍数` 时放行，
  并将完整审批对象写入报告。
- 角色权限：`admin` 全字段；`analyst` 对右侧邮箱脱敏；
  `guest` 对左侧金额与右侧邮箱脱敏。样本中的原记录始终保留未脱敏副本，
  用于追溯核对。
