# 20261208

## 新鲜度阈值与恢复同步闭环（Go 1.24，仅标准库）

本项目用本地 mock 演示“数据源变慢 → 新鲜度阈值触发过期标记 →
图表、问答、定时任务同时失真 → 恢复事件增量同步 → 下游对象逐一确认”的完整闭环。
模块声明为 `go 1.24`，只使用 Go 标准库。

### 运行与测试

```bash
go test ./...
go test -race ./...
go run ./cmd/freshsync -dir artifacts
go build -o /tmp/freshsync ./cmd/freshsync
/tmp/freshsync -dir /tmp/freshsync-json
```

默认演示会把全部 JSON 产物写入 `artifacts/`。

### 规则落地

- 新鲜度判定使用 `当前时间 - 来源最后发布时间 >= 阈值`；阈值边界也会触发 `stale`。
- 报告将 `sources` 与 `downstreamObjects` 分开列出，每个对象都带状态、年龄、版本和原因。
- 一个来源过期时，依赖它的 `chart`、`qa`、`cronjob` 三类下游会一起被标记为失真；
  未受影响的其他来源及其下游保持 `healthy`。
- 恢复同步采用增量 upsert：只合并新增记录、版本更高或校验和变化的记录；
  未变化记录计入 `unchanged`，载荷未返回但原快照已有的记录计入 `preserved` 并继续保留。
- 快照 map 不会被清空，也不会因本次载荷缺少某个 ID 而删除历史记录；失败抓取不修改快照版本。
- `MockFetcher.SetDelay(sourceID, delay)` 可对任意已注册来源注入延迟；
  超过同步超时后生成失败回执，`error` 保留 `context deadline exceeded` 等失败原因。
- 来源同步成功只代表源快照更新，不代表下游完成。下游状态机为
  `refresh_required -> scheduled -> delivered -> confirmed`。
- 延迟调度只写入 `scheduledAt` 和事件，不更新持有副本，也不产生确认；
  必须在调度到期后投递新副本，并由每个下游负责人逐条确认。
- 只有所有下游都持有当前快照 revision、状态为 `confirmed` 且报告无过期原因时，
  `summary.overallSyncComplete` 才为 `true`。

### Mock 场景

- `src_sales_metrics`：销售指标源，新鲜度阈值 600 秒，初始 revision 1，
  包含 GMV、订单数和一条旧渠道快照记录。
- `src_inventory_events`：库存事件源，阈值 3600 秒，在主场景中保持健康。
- 08:11（Asia/Shanghai）销售源年龄达到 11 分钟，触发过期；
  `ds_chart_sales_trend`、`ds_qa_sales_advisor`、`ds_cron_sales_daily` 全部进入过期清单。
- 08:12 恢复事件到达，销售源发布 revision 2：GMV 修正为 v2，订单数不变，
  新增退款金额；旧渠道记录不在新载荷中，但仍保留在原快照。
- 第一次销售同步注入 80ms 延迟、20ms 超时，回执失败且快照停留在 revision 1；
  同一轮库存源同步成功。第二次销售同步以 5ms 延迟成功，回执记录
  `added=[rec_sales_refund_daily]`、`changed=[rec_sales_gmv_daily]`、
  `preserved=[rec_sales_legacy_channel]`。
- 图表和问答随后完成刷新与确认；销售定时任务被延迟调度到 08:15。
  08:14 的待确认报告中只有该定时任务仍为 `scheduled` 且 `syncComplete=false`。
- 08:15 调度到期后执行投递并确认；最终 2 个来源健康、6 个下游全部完成。

### JSON 产物

- `artifacts/freshness_stale.json`：阈值首次触发时的来源与下游清单。
- `artifacts/freshness_after_source_sync.json`：源快照已恢复、下游尚未确认的状态。
- `artifacts/freshness_pending_confirmation.json`：延迟刷新中的定时任务仍未完成的证据。
- `artifacts/freshness_final.json` 与 `artifacts/freshness_report.json`：最终完整报告。
- `artifacts/sync_receipts.json`：初始回执、失败回执、库存回执和恢复回执。
- `artifacts/sync_failures.json`：仅保留失败回执及可读失败原因。
- `artifacts/downstream_objects.json`：六个下游对象、持有版本、刷新状态、事件和确认信息。
- `artifacts/confirmations.json`：每个下游逐一确认的操作人、时间、回执和 revision 变化。
- `artifacts/snapshots.json`：两个来源的当前增量快照，证明旧记录未被清空。
- `artifacts/run_summary.json`：场景时间线、关键 ID、计数、失败原因和产物路径。

### 代码结构

- `cmd/freshsync/main.go`：命令行入口，默认运行完整 mock 场景。
- `internal/freshsync/types.go`：来源、记录、快照、回执、下游和确认模型。
- `internal/freshsync/mock.go`：可对任意来源设置延迟的本地 fetcher。
- `internal/freshsync/snapshot.go`：新增/变化/未变/保留的增量合并。
- `internal/freshsync/sync.go`：带超时的同步回执与失败隔离。
- `internal/freshsync/report.go`：新鲜度阈值评估和来源/下游分离报告。
- `internal/freshsync/downstream.go`：调度、投递、逐一确认状态机。
- `internal/artifact/json.go`：原子写入 JSON 文件。
- `internal/scenario/fixture.go`：确定性双来源、六下游和时间线 mock 数据。
- `internal/scenario/demo.go`：完整恢复编排与 JSON 产物生成。
- `internal/freshsync/*_test.go` 与 `internal/scenario/demo_test.go`：规则和端到端留痕测试。
