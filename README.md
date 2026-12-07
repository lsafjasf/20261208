# 制造故障根因分析（faultrca）

仅使用 Go 1.24 标准库实现。当**设备 / 批次 / 班次**共同变化时，单条日志不足以判定
根因；系统把固定时间窗口与元数据聚合成候选假设，并完整保留人工排除依据、分析版本
和回填记录。

## 核心规则

- **窗口聚合**：日志按 UTC 固定窗口（默认 1 小时）与 `设备+批次+班次+故障码` 聚合为候选，
  评分综合严重度、窗口覆盖度与时间新近度，排序确定性、可复现。
- **低样本只标记**：证据数低于阈值（默认 3 条）的组合标记为 `low_sample`，不参与根因选举。
- **人工排除留痕**：`exclude` 写入排除理由与操作人；旧理由不会被删除，只会被关闭并保留。
- **新证据重新纳入**：被排除组合的证据量在下一轮增长时自动重新纳入，原排除记录标记为
  `retained-inactive` 并登记触发它的新证据；也可手动 `reinclude`。
- **假设迁移可追踪**：每轮对比上轮领导假设，记录 `HypothesisChange`（含初始、接管、迁移）。
- **维修记录不可变**：已完成维修只追加、不可改写；`store.Save` 会比对磁盘内容，任何篡改返回
  `ErrImmutable`。
- **异常批次本地 mock 重演**：故障量同时超过绝对下限且显著高于批次均值时，用确定性本地
  mock 重演一次（同批次结果可复现），重演记录以 `mock_replay` 来源作为回填证据，且每批只重演一次。
- **回填留痕**：迟到日志（事件时间早于已知事件视界）与重演记录都写入 `backfills.json`。

## 持久化文件（JSON）

所有状态位于 `--state` 目录，写入采用「临时文件 + 同目录原子 rename」，并通过
`os.Root`（Go 1.24）把访问限制在该目录内，阻断路径穿越：

| 文件 | 内容 |
| --- | --- |
| `logs.json` | 已摄入的制造日志 |
| `exclusions.json` | 排除依据（含已关闭、被新证据重新纳入的记录） |
| `analysis_versions.json` | 追加式分析版本快照与假设变更 |
| `backfills.json` | 迟到与 mock 重演回填记录 |
| `repairs.json` | 已完成维修（不可变、只追加） |
| `replay_cursor.json` | 已重演批次游标，保证每批只重演一次 |

## 快速开始

```bash
# 脚本化端到端演示：聚合 -> 排除 -> 新证据重新纳入 -> 异常批次重演 -> 不可变校验
go run ./cmd/faultrca demo --state /tmp/faultrca-demo

# 单步操作
go run ./cmd/faultrca run    --state state --logs examples/logs_round1.json
go run ./cmd/faultrca exclude  --state state --device DEV-A --batch B1 --shift S1 \
  --fault F42 --reason "人工点检正常" --operator analyst.li
go run ./cmd/faultrca run      --state state
go run ./cmd/faultrca reinclude --state state --device DEV-A --batch B1 --shift S1 --fault F42
go run ./cmd/faultrca repair   --state state --id R1 --device DEV-A --batch B1 \
  --shift S1 --fault F42 --action "更换主轴轴承"
go run ./cmd/faultrca status   --state state
```

## 代码结构

- `internal/domain`：核心领域类型（日志、候选、排除、版本、回填、维修）。
- `internal/aggregate`：时间窗口聚合与确定性评分。
- `internal/replay`：确定性本地 mock 重演与异常批次判定。
- `internal/store`：`os.Root` 目录约束、原子 JSON 读写、维修不可变保护。
- `internal/engine`：每轮分析编排（摄入、重演、排除保留、重新纳入、假设迁移、版本追加）。
- `cmd/faultrca`：CLI 与脚本化演示。

## 测试

```bash
go test ./...
go vet ./...
```
