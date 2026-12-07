# 学习分析权限服务 (learninganalytics)

一个只依赖 Go 1.24 标准库的本地学习分析服务，演示「按角色限制汇总粒度、
小样本隐私保护、导出随权限重新授权、访问留痕不可删除」的完整闭环。

## 需求与实现对照

| 需求 | 实现位置 |
| --- | --- |
| 导出汇总跟随权限变化重新授权 | `internal/permissions/manager.go` 的 `ExportGrant` 绑定授权时的权限版本；`VerifyExport` 发现版本变化即返回 `ErrStaleExport` |
| 历史访问记录不可删除 | `internal/store/accessors.go` 只有追加/读取，`DeleteAccess` 永远返回 `ErrImmutable` |
| 样本不足只显示区间、不开放下钻 | `internal/analytics/analyzer.go` 中 `SparseThreshold=5`，稀疏分组只给固定十分位 `band`，`DrillDown` 恒为空 |
| 本地 mock 提供稀少分组 | `internal/analytics/mock.go` 中 `g-small-a`、`g-small-b` 各只有 2 名学生 |
| 区间结果/授权变化/访问留痕分别写 JSON | 数据目录下 `intervals.json`、`authorization.json`、`access.json` 三个独立 JSON 数组文件 |
| 学习分析给出进度与薄弱点，且小样本不可反推个人 | `internal/analytics/progress.go`（环比方向+聚合薄弱点），稀疏时仅给区间移动、抑制低于阈值的薄弱点 |
| 汇总粒度由 Go 1.24 标准库按角色限制 | `internal/permissions/policy.go` 纯标准库实现的角色-粒度策略 |
| 导出范围与明细权限分别判断 | `Permission.AllowExport` 与 `Permission.AllowDrillDown` 独立判断 |
| 权限改变后旧缓存立即失效 | `ChangeRole` 同步提升权限版本并调用 `Cache.InvalidateUser`，缓存键也带权限版本 |

## 角色策略

| 角色 | 最大汇总粒度 | 可导出 | 可下钻明细 |
| --- | --- | --- | --- |
| admin | student（个人） | 是 | 是 |
| teacher | group（班级/分组） | 是 | 否 |
| student | period（周期） | 否 | 否 |

粒度为有序等级 `period=1 < group=2 < student=3`，请求级别超过角色上限即拒绝。
无论角色高低，稀疏分组（人数 < 5）都只返回区间，且永不附带明细。

## 隐私保护设计

- 区间使用固定十分位带宽（如 `60-69`），而非数据自身的最小/最大值，避免稀疏
  分组通过区间反推出个体分数。
- 稀疏结果抑制 `mean/lower/upper`，只保留带宽标签；明细 `drillDown` 不写入。
- 聚合薄弱点按「命中该知识点的人数」过滤：稀疏群体中命中人数不足阈值的知识点
  不输出，结果只含聚合层面的知识点，不含任何学生身份。
- 环比进度在稀疏时只比较两个带宽的移动方向，不输出精确均分差。

## 运行与测试

```bash
# 端到端演示（在 ./data 下生成三个 JSON 文件）
go run ./cmd/analytics -data ./data

# 全部单元/集成测试
go test ./...

go vet ./...
```

演示脚本依次展示：大分组精确统计、稀疏分组仅区间、教师下钻被拒、管理员下钻、
学生导出被拒、教师导出授权、权限变更后旧导出失效需重新授权、降级后分组查询被拒、
访问留痕不可删除。

## 目录结构

```
cmd/analytics/main.go        演示入口
internal/models/             用户、分组、记录与三类持久化事件类型
internal/permissions/        角色策略、权限版本、导出授权、缓存失效
internal/store/              os.Root 受限目录下的仅追加 JSON 文件存储
internal/analytics/          mock 数据、聚合引擎、区间/薄弱点/进度、缓存
internal/service/            权限校验 + 审计留痕的应用编排层
```

## 持久化与并发说明

- 三个文件均为 JSON 数组，每次追加采用「写临时文件 + 原子 rename」，避免半截写入。
- 文件读写通过 Go 1.24 的 `os.Root.OpenFile` 限定在数据目录内；rename 路径额外做
  `filepath.Base`/分隔符校验，拒绝路径穿越。
- 存储序列号由文件层统一分配并单调递增，调用方无法覆盖或重写历史。
- `Manager` 与 `Cache` 各自带读写锁；缓存键包含 `(用户, 粒度, 分组, 周期, 权限版本)`，
  权限版本不同即视为不同条目，旧权限快照永远不会被再次返回。
