# 20261208

## 指标迁移下线检查（Go 1.24，仅标准库）

基于本地 mock 的两条指标血缘，验证别名与派生引用，按迁移批次执行下线检查，
并把迁移清单落成 JSON 文件，与旧解释并存。

### 运行

```bash
go run ./cmd/metricmigration                 # 默认输出 artifacts/migration_checklist.json
go run ./cmd/metricmigration -out /tmp/x.json
go test ./...
```

### 规则落地

- 血缘边分 `alias`（别名）与 `derived`（派生），沿血缘反向追溯全部依赖指标。
- 引用扫描覆盖报表（report）、图表（chart）、定时任务（cronjob），
  直接引用与经由别名/派生的间接引用都会被识别，并记录验证路径 `viaPath`。
- 已改指替代指标（`migrated=true`）的调用方不再计入；扫描结果只保留
  仍指向旧指标的调用方。
- 负责人确认（`ownerConfirmed`）只代表口径可替换，不等于迁移完成；
  迁移完成仅以“无残留调用方”判定。
- 仍被引用的旧指标，即使负责人点了下线（`deactivateRequested=true`），
  检查结论也是 `blocked`，不会被停用；引用清空后才是 `deactivate_allowed`。
- 替代口径 `replacementMetricId` 与确认人 `confirmer` 按条目记录；
  旧解释保存在 `legacyExplanation`，清单写入独立 JSON，不覆盖任何旧文件。

### Mock 场景

- 血缘一 `metric_gmv_old`：一个别名 + 两级派生，3 个调用方仍引用，下线被阻断。
- 血缘二 `metric_dau_old`：一个别名，调用方已全部迁移，允许停用。

### 代码结构

- `internal/lineage`：血缘图、依赖追溯、引用扫描。
- `internal/mockdata`：两条血缘的 mock 数据。
- `internal/batchplan`：迁移批次与替代口径、确认人。
- `internal/migration`：按批次执行检查并生成清单结果。
- `internal/checklist`：JSON 落盘，保证与旧解释并存。
- `cmd/metricmigration`：程序入口。
