# 分析结论证据包（evidencepack）

导出分析结论时，结论的可复现性依赖四类证据：**查询、图表、样本、模型版本**。
本项目用 Go 1.24 标准库实现证据包的构建、选择性导出、补包与访问授权，
任何一类证据缺失都会在包内显式记录为“缺口”，而不是静默通过。

仅依赖标准库（`crypto/sha256`、`encoding/json`、`archive/zip`、`os` 等），无第三方依赖。

## 需求与实现对应

- **四类证据齐全才算完整**：`internal/evidencepack/types.go` 定义
  `query/chart/sample/model_version`；`builder.go` 逐类检查并生成 `checks.json`，
  缺项写入 `gaps.json`，`Package.Complete` 仅在零缺口时为真。
- **按查询生成复现清单**：`repro.go` 的 `BuildQueryRepro` 从查询工件派生
  复现步骤（锁定数据版本 → 设置参数 → 执行 SQL → 导出结果 → 哈希归档），
  随包落盘为 `query_manifest.json`。
- **选择性导出，缺口清单与主包一起生成**：`export.go` 的 `Store.Export`
  对未选择的类型和主包中本就缺失的类型统一生成 `gaps.json`，与压缩包同目录、
  同 zip 内各放一份，下载者能直接看到结论缺口。
- **数据更新建新包，旧包不被覆盖**：包 ID 由数据版本 + 各工件内容哈希确定
  （`buildID`，时间戳不参与），同数据可复现同一 ID，数据变化必然产生新 ID；
  `Store.Save` 用 `O_CREATE|O_EXCL` 独占创建，重复保存返回 `ErrExists`。
- **补包不改写原检查结果**：`supplement.go` 把补件存到
  `ledgers/supplements/` 并在 `ledgers/supplements.json` 追加记录，
  原包目录只读（文件 `0444`）、原始 `checks.json` 保持“缺失”状态；
  已存在的类型拒绝补件，防止变相改写。
- **访问授权写入独立 JSON**：`authz.go` 将授权追加到
  `ledgers/authorizations.json`，支持 `viewer/auditor` 角色与过期时间，
  全程不打开或修改任何包目录。
- **本地 mock 模拟缺件**：`source.go` 的 `MockSource` 通过 `Missing` 集合
  让任意类型返回 `ErrMissing`，无需外部服务即可复现不完整证据包。

## 目录结构

```
internal/evidencepack/
  types.go       四类证据、检查结果、缺口、复现清单、包清单等领域类型
  source.go      Source 接口与可配置缺件的本地 MockSource
  repro.go       按查询生成复现清单
  hash.go        SHA-256 与确定性 JSON 哈希
  builder.go     收集证据、记录检查/缺口、计算确定性包 ID
  store.go       不可变存储、只读落盘、目录快照
  export.go      选择性导出与随包缺口清单（zip）
  supplement.go  补件独立存储 + 追加式补件台账
  authz.go       访问授权台账与鉴权
cmd/evidencectl/ 命令行入口（demo/build/export/supplement/grant）
```

存储布局：

```
<store>/
  packages/<id>/{package,checks,gaps,query_manifest}.json + artifacts/...
  exports/<id>/{export.json,gaps.json,<id>.zip}
  ledgers/supplements.json、authorizations.json
  ledgers/supplements/<pkg>/<kind>/*.bin
```

## 快速开始

```bash
go test ./...                                   # 运行全部单元测试
go run ./cmd/evidencectl demo -store ./evdata   # 端到端演示缺件/导出/补包/授权/版本更新
```

分步命令：

```bash
go run ./cmd/evidencectl build -store ./evdata -version v1 -missing sample
go run ./cmd/evidencectl export  -store ./evdata -package <PKG_ID> -include query,chart
go run ./cmd/evidencectl supplement -store ./evdata -package <PKG_ID> \
  -kind sample -id v1-sample-late -title "补送样本" -file sample.bin
go run ./cmd/evidencectl grant -store ./evdata -package <PKG_ID> \
  -grantee reviewer@example.com -role auditor -hours 24
```

## 不可变性如何被保证

- 包内所有文件以 `0444` 只读权限落盘，并 `fsync` 目录。
- 写入采用独占创建，已存在即返回 `ErrExists`，不存在覆盖路径。
- 补件与授权只写 `ledgers/`，测试用 `Snapshot` 对包目录做逐文件哈希前后比对，
  断言补包/授权之后原包零变化（见 `store_test.go`）。
