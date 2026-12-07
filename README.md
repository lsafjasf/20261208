# 应急路线推荐服务（Go 1.24 标准库）

本地 mock 拥堵数据驱动的应急路线推荐与方案生命周期管理。仅依赖 Go 1.24 标准库
（`container/heap`、`encoding/json`、`flag`、`os` 等），无任何第三方模块。

## 业务规则与实现映射

- 外部路况中断后持续监测：`internal/engine/engine.go` 的 `Monitor` 每个时刻重算仍有效
  （含已人工确认）的方案；不可达或路线变化即产出失效版本，不修改旧记录。
- 新推荐不覆盖旧路线：`internal/store/store.go` 只追加 `PlanVersion`，写入采用
  临时文件 + rename 原子替换；同一路线无变化时不重复产生版本。
- 容量未确认不得进入最优方案：`internal/filter/filter.go` 中容量检查要求
  `capacityConfirmed=true` 且容量满足需求；未确认资源即使路线最短也只能作为
  `optimal=false` 的候选版本。
- 地点、容量、更新时间联合筛选：三维度分别判定，任一不过即整体不合格，每项结论
  都带 `source` 与 `updatedAt`，随推荐版本落盘。
- 拥堵本地 mock：`internal/mock/scenario.go` 构造路网、资源和分时刻拥堵事件，
  无外部路况调用，所有边和资源均带来源标识。
- 三类事件分版本进入 JSON：`recommend`（新推荐）、`invalidate`（失效标记）、
  `confirm`（人工确认）各自是独立版本，输出到 `artifacts/plan_versions.json`。

## 运行

```bash
go run ./cmd/emergencyroute run      # 跑 4 个时刻的完整场景并打印版本流
go run ./cmd/emergencyroute show     # 回放 JSON，展示路线、筛选结论与每项来源
go run ./cmd/emergencyroute confirm -plan 'A->B:R1' -operator zhang
go test ./...                        # 单元测试
```

## 场景时间线

- 08:00 首轮推荐：R1 为最优，R2 路线同样短但容量未确认只能当候选，R3 容量不足、
  R4 数据过期被筛掉，筛选结论随版本落盘。
- 08:20 本地 mock 封路：R2 不可达触发中断失效，R1/R5 绕行触发路线变化失效，
  随后生成新版本推荐。
- 08:30 封路持续，无路线变化因此不产生重复版本；人工确认 R1 当前方案。
- 08:40 道路恢复且拥堵变化：已确认的 R1 方案仍被监测到路线变化并标记失效，
  再生成新推荐版本；R2 恢复可达但依旧不是最优。
