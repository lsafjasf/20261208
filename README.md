# 20261208

Repository initialized for 20261208.

## exportguard

纯 Go 1.24 标准库实现的服务端汇总导出守卫，解决「分组太细可直接指向个人」的
最小样本量（k-匿名）问题，并用绑定维度与有效期的例外审批控制稀少切片放行。

### 安全模型

- 服务端逐项鉴权：对请求中的每个维度按 `租户 + 角色 + 数据集 + 维度` 组合
  检查权限矩阵，任一维度拒绝即整体拒绝（`internal/permission`），前端绕过无效。
- 服务端最小样本量：基于 mock 明细重新聚合，逐组判断 `count >= 5`；
  样本不足的分组默认抑制，指标值返回 `null`（`internal/anonymize`）。
- 例外审批绑定维度与有效期：审批必须与查询维度集合精确匹配，且在
  `valid_from <= now < valid_until` 内才放行；过期或吊销后自动回到
  最小样本量判断（`internal/store/approvals.go`）。
- 历史结果不能绕过检查：每次导出都重新鉴权、聚合、判定；导出依据只追加到
  `export_records.json` 供审计，服务端从不读取历史记录来放行新请求。
- 落 JSON 的结构体字段全部可导出，并有反射测试防止
  `encoding/json` 静默丢字段（`internal/model/export_test.go`）。
- JSON 文件访问通过 Go 1.24 的 `os.Root` 限定在数据目录内，写入采用
  同目录临时文件 + 原子 rename。

### 目录结构

- `cmd/exportguard`：HTTP 服务入口，含有效/过期两份种子审批。
- `internal/model`：请求、响应、审批、导出依据等领域类型。
- `internal/permission`：服务端权限矩阵与逐项检查。
- `internal/datasource`：本地 mock 明细，含单样本稀少维度组合。
- `internal/anonymize`：逐组最小样本量守卫与审批依据快照。
- `internal/store`：`approvals.json` 与 `export_records.json` 持久化。
- `internal/service`：导出流程编排与审计落盘。
- `internal/httpapi`：标准库 `net/http` 路由。

### 运行与测试

```bash
go test ./...
go run ./cmd/exportguard -addr :8080 -data data
```

### HTTP 接口

- `POST /v1/exports`：执行导出，返回逐项维度检查、逐组判定与抑制结果。
- `POST /v1/approvals`：创建例外审批（必填维度集合与 RFC3339 有效期）。
- `GET /v1/approvals?include_expired=true`：查看审批（默认隐藏已过期）。
- `POST /v1/approvals/{id}/revoke`：吊销审批。
- `GET /v1/records`：查看导出审计依据（含审批有效期快照）。

### 示例

```bash
curl -s -X POST localhost:8080/v1/exports \
  -H 'Content-Type: application/json' \
  -d '{"tenant_id":"t-acme","role":"analyst","dataset_id":"people",
       "dimensions":["region","city"],"metric":"salary_sum"}'
```

mock 数据中 `region=west, city=remote-1` 只有 1 人，默认被抑制；
为 `["region","city"]` 创建有效期内审批后才会放行，响应与
`export_records.json` 中都会保留审批 ID 及有效期快照。
