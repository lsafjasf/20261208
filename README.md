# attribution — 迟到数据 / 口径调整 / 业务起伏叠加下的异常归因

Go 1.24、仅标准库。当迟到数据、统计口径切换与真实业务起伏同时出现在一个
指标窗口时，系统不看最终值下结论，而是先把**事件发生时间**（`event_time`，
决定归属窗口）与**入库时间**（`ingest_time`，决定是否迟到）分开，再按批次
维护固定顺序的候选解释；回刷前后的结论并排保留，人工固定原因必须通过
“时间窗 + 来源”双命中闸门，证据缺口自动回到待复核。

## 场景（2026-12-03 .. 2026-12-07，gmv，基线 12000）

- `2026-12-05`：观测 16000（+33.3%），营销日历 `EV-CAMP-1205` 同窗口同来源
  命中 → 固定 `business_fluctuation`（+4000）。
- `2026-12-06`：首版快照 7200（-40.0%）。两次不合格确认（人工备注来源
  `ops_manual`、另一窗口的入库回执）被闸门拒绝；迟到批次 `B-LATE-20261206`
  补入 4 条事件属于 12-06、合计 4800 元的记录（入库时间 12-08 08:30），
  新快照 12000，重算解释 `RUN-0004` 主因 `late_data`；凭
  `EV-LATE-RECEIPT-1206`（窗口 12-06 + 来源 `ingest_pipeline`）重新确认。
  同一迟到批次重复送入 3 次：第 2、3 次全部按 `RecordID` 判重。
- `2026-12-07`：口径 `CAL-V1-CREATED`（含取消单）切换为
  `CAL-V2-PAID`（仅 paid，事件时间 12-07 生效）。现行口径 8800，旧口径桥接
  11200，口径差额 -2400；流量日报估算真实业务回落约 -800。凭
  `EV-CAL-NOTICE-1207`（`caliber_registry`）固定 `caliber_adjustment`；
  用流量证据去固定口径原因会因来源不符被拒绝。

## 规则如何落地

- **事件时间 vs 入库时间**：窗口按 `event_time` 的 Asia/Shanghai 自然日分桶；
  `ingest_time` 晚于窗口结束 + 24h 宽限才计为迟到（`internal/timewin`、
  `internal/aggregate`）。
- **按批次维护解释顺序**：每个 run 的解释固定按 `late_data(1) →
  caliber_adjustment(2) → business_fluctuation(3) → unresolved(4)` 排列，
  顺序来自 `domain.CauseOrder`，用 `slices`/稳定排序与单调 `RUN-xxxx` 序号
  保证；批次触发新 run，旧 run 永不改写。
- **回刷前后并排保留**：每个案例生成
  `comparisons/CASE-<window>_<metric>_before_after.json`，含 `before_run`、
  `after_run`、前后快照与逐原因 `explanation_pairs`。
- **双命中闸门**：确认时逐条证据校验 `evidence.window_id == 案例窗口` 且
  `evidence.source == 该原因要求来源`；至少一条双命中才允许固定，否则写入
  结构化 `gaps` 并把案例置回 `pending_review`（`internal/gate`）。
- **旧快照不删、重算只影响对应窗口**：每次重算追加 `SNAP-xxxx`，
  `SNAP-0004`（12-06 初值 7200）与 `SNAP-0006`（回刷 12000）并存；
  摄入只对本次接受记录触及的事件窗口重算。
- **mock 可重复送入**：`mock` 导出批次 JSON，`ingest` 按 `RecordID` 幂等；
  重复投递只增加 delivery 记录与 duplicate 计数，不新增事实/快照。
- **JSON 分开保存证据链**：`snapshots/`、`explanations/`（每次解释一个
  `RUN-*.json`）、`confirmations/`（每次确认一个 `CONF-*.json`，含
  `gate_checks` 与完整 `evidence_chain`，重新确认带 `reconfirms`）、
  `comparisons/` 各自独立文件，`store.json` 是总账，
  `artifacts/attribution_report.json` 是汇总报告。目录写入使用 Go 1.24 的
  `os.OpenRoot` 限定在数据目录内。

## 快速开始

```bash
go test -race ./...
go build ./...

# 一键复现完整剧本（重建 artifacts/attribution 与汇总报告，固定场景时钟）
go run ./cmd/attribution demo

# 本地 mock 迟到记录并可重复送入
go run ./cmd/attribution mock --kind late --out /tmp/late-batch.json
go run ./cmd/attribution ingest --data-dir /tmp/attr-data --in /tmp/late-batch.json
go run ./cmd/attribution ingest --data-dir /tmp/attr-data --in /tmp/late-batch.json   # 4 duplicates

# 人工闸门：弱证据被拒 / 合格证据通过
go run ./cmd/attribution confirm --data-dir artifacts/attribution \
  --case CASE-2026-12-06_gmv --cause late_data \
  --evidence EV-MANUAL-1206 --reviewer cli-check --note "CLI gate check"
go run ./cmd/attribution list --data-dir artifacts/attribution
go run ./cmd/attribution report --data-dir artifacts/attribution
```

`demo` 生成的标准计数：batches=2、deliveries=3、records=32、snapshots=6、
runs=4、confirmations=4、cases=3、confirmed=3、pending=0。对已生成目录再执行
弱证据 `confirm` 会追加 `CONF-0005/0006` 并把对应案例退回待复核，与
`confirmations/` 中的证据链一一对应。

## 命令一览

| 命令 | 作用 |
| --- | --- |
| `attribution demo` | 重置并回放完整剧本：3 次投递（含 1 次重复）、4 个 run、4 次脚本确认、对比包与报告 |
| `attribution mock --kind late\|initial` | 导出可重复投递的本地 mock 批次 JSON |
| `attribution ingest --data-dir DIR --in BATCH.json` | 摄入批次，按 `RecordID` 去重，仅重算触及窗口的新快照 |
| `attribution explain --window W --phase initial\|backfill --batch B` | 基于最新快照生成有序解释并更新案例时间线 |
| `attribution confirm --case ID --cause C --evidence E1,E2` | 执行窗口+来源闸门，落盘确认证据链并更新案例状态 |
| `attribution compare` | 重写所有案例的回刷前后并排对比包 |
| `attribution report` | 重写汇总 JSON 报告 |
| `attribution list` | 查看投递、案例与确认链状态 |

所有命令支持 `--now RFC3339` 固定时钟；不传时使用真实时钟（人工 CLI 操作
会留下纳秒时间戳，和剧本的固定 `2026-12-08T09:00:00+08:00` 区分）。

## 产物布局

```
artifacts/
├── attribution_report.json            # 汇总：计数、投递、每案例前后对比包
└── attribution/
    ├── store.json                     # 总账：批次/投递/记录/口径/证据/快照/run/确认/案例
    ├── snapshots/SNAP-0001_2026-12-03.json ... SNAP-0006_2026-12-06.json
    ├── explanations/RUN-0001_2026-12-05.json ... RUN-0004_2026-12-06.json
    ├── confirmations/CONF-0001_*.json ... CONF-0004_*.json
    └── comparisons/CASE-2026-12-05_gmv_before_after.json 等 3 份
```

`artifacts/result.json` 与 `artifacts/workspace.json` 由运行 harness 维护，
本程序不读写。

## 代码结构

- `internal/domain`：全部 JSON 类型、原因常量与固定顺序
- `internal/timewin`：Asia/Shanghai 事件日窗口、迟到宽限、百分比格式
- `internal/mockdata`：确定性剧本数据（2 个批次 32 条记录、2 个口径、6 条证据）
- `internal/aggregate`：按事件时间选口径、按口径状态过滤、窗口聚合与 v1/v2 桥接
- `internal/explain`：四候选有序解释、评分/置信度与中文说理
- `internal/gate`：窗口+来源双命中校验、缺口与缺失维度
- `internal/store`：`store.json` 加载、临时文件+原子改名、ID 序列与查找
- `internal/artifacts`：`os.Root` 限定目录的分文件 JSON 写入与报告输出
- `internal/service`：摄入/重算/解释/确认/对比/报告编排与一键 demo
- `cmd/attribution`：CLI 入口与子命令

## 测试

```bash
go test -race ./...
go vet ./...
gofmt -l cmd internal
```

测试覆盖：事件时间分窗与迟到判定、口径过滤与 -2400 桥接、12-05/12-06
前后/12-07 三套解释黄金值、闸门通过与两类缺口拒绝、demo 全量计数与文件链、
重复喂入幂等且不新增快照、拒绝后案例回退待复核且可从磁盘重载、两次 demo
的 `store.json` 逐字节一致。
