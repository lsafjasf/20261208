# schemaguard — Schema 版本 × 任务依赖的迁移风险闸门

上游字段发生改名、删除或改类型，而下游任务仍在运行时，结构风险并未解除。
本项目用 Go 1.24 标准库实现一个确定性的 Schema 迁移守卫：先把 Schema 版本
与任务依赖逐项比对，再做“新类型能否容纳旧值”的迁移前校验，把可自动迁移项
与阻断项分开；无法判定的字段进入观察名单，绝不注入默认值强行通过。每一轮
运行都留下带 SHA-256 的证据，结构映射与每轮回滚依据分别落在独立 JSON 文件。

## 运行

```bash
go run . demo            # 比对 + 分类 + 自动子集迁移 + 写映射/依据/证据
go run . rollback        # 校验最新依据快照哈希并恢复原始记录，追加回滚证据
go run . rollback --run run-20261207T190413.648454Z-7d58   # 回滚指定轮次
go run . verify         # 复核 runs/index.jsonl 全部哈希与最新依据链
go test ./... -count=1   # 13 个单元/端到端用例
go vet ./...
```

所有命令支持 `--root DIR`（默认 `artifacts`）。仅使用 Go 标准库，`go.mod`
声明 `go 1.24`，无第三方依赖、无需网络。

## 内置确定性 Mock 场景

- Schema：`commerce.orders`，`orders-v1 -> orders-v2`。
- 6 个下游任务：3 个绑定旧版的运行中任务（订单流、历史归档、风险信号）、
  1 个排队任务（发票队列）、1 个已成功任务（旧报表）、1 个已在新版的运行中
  看板。
- 8 条本地 mock 记录（seed `40007`），`mixed_signal` 依次注入
  number / string / bool / null / float / object / array / 数字字符串，
  `status` 含枚举外值 `refunded`，`amount_cents` 含 int32 上限
  `2147483647`，`trace_id` 为合法 UUID。

## 判定结果（与场景契约一致）

- 自动迁移 5 项：`order_id->order_key` 改名、`amount_cents` int32->int64
  宽化保值、`trace_id` string->uuid 校验保值、`customer_note->customer_comment`
  改名、新增可选 `channel`（旧记录保持缺席，不写默认值）。
- 阻断 3 项：`status` string->枚举（第 7 行 `refunded` 不可容纳）、
  `mixed_signal` any->string（8 条中 6 条类型不可容纳）、`archived_at`
  被删除但运行中的归档任务仍依赖。
- 观察 1 项：`event_payload` any->object，8 个样本虽全为对象，但 `any`
  不能保证未来旧值都是对象，判定 `undetermined`，进观察名单。
- 无影响 1 项：`deprecated_flag` 删除仅被已成功的旧报表任务引用，保留映射
  与回滚依据但不阻断。
- 汇总：`openStructuralRisk=true`、`fullMigrationAllowed=false`、
  `automaticSubsetAllowed=true`；自动子集只应用 5 个 auto 映射，其余字段
  原样透传。

## 产物（`artifacts/`）

- `schema_mapping.json`：结构映射 + 版本/依赖比对 + 分类计划
  （`schemaguard.structural-mapping/v1`）。
- `state/current_records.json`：mock 注入的原始记录；
  `state/migrated_records.json`：仅自动子集的迁移结果；
  `state/restored_records.json`：回滚恢复副本。
- `rollback_basis.json` 与 `rollback/<runId>/rollback_basis.json`：
  每轮回滚依据（映射/快照/迁移结果哈希、已应用映射、反向映射、回滚步骤）。
- `rollback/<runId>/before_records.json`：迁移前原样快照。
- `runs/<runId>.json`：每轮不可覆盖的运行证据（Go 版本、输入输出哈希、
  完整计划、内嵌依据、消息）；`runs/index.jsonl` 为追加式索引，逐行带
  证据文件 SHA-256。

回滚不覆盖历史证据，而是新增 `rollback-run-*` 证据并把快照原样恢复到
`state/current_records.json`；`verify` 可复核整条哈希链。

## 代码结构

- `main.go`：CLI 入口与汇总输出。
- `types.go`：证据/映射/依据等 JSON 契约类型。
- `mock.go` / `mock_fixture.go`：确定性场景、任务依赖与混合类型记录。
- `contain.go`：JSON 类型识别与新类型容纳性判定（compatible /
  incompatible / undetermined）。
- `plan.go`：Schema 版本 × 任务依赖比对、四桶分类与风险汇总。
- `migrate.go`：自动子集迁移（改名/宽化/校验保值/可选新增不注默认）。
- `artifact.go`：JSON 落盘、SHA-256、运行 ID、JSONL 索引。
- `run.go`：demo / rollback / verify 编排与哈希校验。
- `plan_test.go` / `e2e_test.go`：分类规则、黄金记录哈希与端到端证据链测试。
