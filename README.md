# nlqlineage：自然语言请求的查询/图/摘要血缘服务

仅使用 Go 1.24 标准库实现。把自然语言请求生成候选查询、表格、图与摘要，
三类结果通过统一版本坐标互相对照；图内聚合与表格数值冲突时强制拦截、不得发布；
所有口径对照与人工选择都写入只追加的 JSON 账本，支持按具体版本整组回退。

## 需求到实现的对照

- 三种结果互相对照：`internal/pipeline/assemble.go` 中查询、表格、图、摘要均携带
  同一 `VersionCoord`，并通过 `cross_refs` 互相引用。
- 冲突不得发布：`internal/reconcile/reconcile.go` 逐键比较表格值与图内聚合值，
  `Publishable=false` 时 `Decide` 返回 `ErrBlocked` 并写入 `publish_blocked` 事件。
- 本地 mock 回放：`internal/mockengine/engine.go` 只对请求自带 rows 做内存聚合，
  每个候选的表格/图解释逐一回放，不访问外部数据源。
- 版本坐标落 JSON：`internal/ledger/ledger.go` 维护只追加的 `events.jsonl`，
  每个事件带 `version/content_hash/revision_hash/event_index`，revision 哈希成链。
- 人工选择留痕：落选候选的未采用原因保存在 `Selection.rejected_candidates`，
  区分 `manual` 与 `auto` 来源，随整组结果进入快照与账本。
- 查询版本绑定可视化配置：`ChartArtifact` 内嵌 `VizConfig` 且 `query_ref` 指向查询坐标。
- 整组回退：`Rollback` 撤回目标版本之后的全部关联 bundle，并在重开账本时重建状态。

## 目录结构

```
cmd/nlqlineage/        CLI 入口：demo / serve / lineage
internal/model/        领域模型、版本坐标、账本事件
internal/mockengine/   本地 mock 数据回放与聚合
internal/reconcile/    表格与图口径/数值对照
internal/ledger/       只追加 JSONL 账本、哈希链、原子快照
internal/pipeline/     编排：接入、人工选择、发布、回退、状态投影
internal/httpapi/      标准库 net/http 接口
internal/cli/          端到端剧本与报告输出
artifacts/             演示请求 fixture
```

## 运行

```bash
# 端到端剧本：冲突拦截 -> 落选留痕 -> 两次发布 -> 回退到具体版本 -> 重开校验
go run ./cmd/nlqlineage demo -data ./data -request artifacts/demo-request.json

# 启动 HTTP 服务
go run ./cmd/nlqlineage serve -addr :8080 -data ./data

# 查看当前血缘投影
go run ./cmd/nlqlineage lineage -data ./data

# 测试与竞态检测
go test ./...
go test -race ./...
```

## HTTP 接口

- `POST /v1/requests`：接入请求，返回每个候选的回放与口径对照结果。
- `POST /v1/decisions`：提交人工选择；冲突时返回 `409` 及 `blocked` 明细。
- `GET /v1/lineages` / `GET /v1/lineages/{id}`：查看血缘与版本状态。
- `POST /v1/lineages/{id}/rollback`：按 `target_version` 整组回退，`0` 表示撤回全部发布。
- `GET /healthz`：健康检查。

## 数据文件

- `events.jsonl`：只追加账本，每行一个事件，`revision_hash` 引用上一事件形成哈希链；
  任意篡改都会在重开时被检测到。
- `snapshots/vN.json`：每次发布的不可变整组快照（发布时刻状态）。
- `state.json`：由账本事件重建的当前投影，标记每个版本 `active/withdrawn`。

## 发布闸门规则

候选同时满足以下条件才可发布，否则只能产生拦截记录：

1. 表格解释与图解释的 `operation` 和 `field` 完全一致（口径一致）；
2. 每个维度键的表格聚合值与图聚合值在误差 `1e-9` 内相等，且不存在单边缺失键。
