# batchimport — 容错批次导入与失败项修复（Go 1.24，纯标准库）

面向“导入批次混有错误行”的场景：成功行逐行入库并持久化，错误行按**规则版本**隔离、
原样保留字节与校验值；修复后**只重试失败项**，重试使用全新尝试与全新行号，
重复提交（含跨进程、并发）不会产生第二份入库结果。

## 快速开始

```bash
bash scripts/demo.sh        # 一键复现：mock -> import -> 重复提交 -> repair -> retry -> verify -> go test -race
# 或分步：
go run ./cmd/batchimport mock
go run ./cmd/batchimport import
go run ./cmd/batchimport import   # 同一批次同一文件：replayed=true，不二次入库
go run ./cmd/batchimport repair
go run ./cmd/batchimport retry
go run ./cmd/batchimport verify
go test ./...
```

默认布局（均可用 flag 覆盖，见 `go run ./cmd/batchimport --help` 或各子命令 `-h`）：

- 夹具目录：`testdata/batches/20261208/`
  - `import.csv`：8 条数据行，含正常行、GBK 异常字节（L3）、截断 UTF-8（L6）、
    重复主键 `FB-0001`（L5，与 L2 同键）、缺姓名（L8）、列数错误（L9）
  - `rules.json`：规则版本 `rules-20261208-v1`（全部问题类型隔离）
  - `rules-v2-dup-reject.json`：`rules-20261208-v2`（重复主键改为终态拒绝）
  - `fixes.csv`：按**旧物理行号**给出 5 条修复指令
  - `retry.csv`：`repair` 生成的仅含 5 个失败项的新文件（新行号 L2–L6）
- 批次 JSON 固定清单：`artifacts/batches/batch-20261208-0003.json`
- 原始字节证据：`artifacts/quarantine/<batch>/<attempt>/row-L<n>-<sha12>.raw`
- 持久化存储（主键索引 + 隔离记录 + 提交幂等账本）：`artifacts/state/store/*.json`

## 需求与实现对照

| 要求 | 实现位置 | 可验证证据 |
| --- | --- | --- |
| 修复前后不复用旧行号 | 行身份为 `BatchID/AttemptID/L<物理行>`；重试是新 Attempt，`retry.csv` 重新编号；清单 `fixes[].origin_line_no -> new_line_no` | `internal/repair/repair.go` `Build`；`internal/pipeline/importer_test.go` `TestRepairRetriesOnlyFailedItemsWithFreshRowNumbers` |
| 编码转换失败保留原始字节 | 严格 UTF-8 转换失败即隔离；原始行字节同时写 `.raw` 文件、base64、SHA-256；隔离记录不可变 | `internal/encodingx/decode.go`、`internal/pipeline/importer.go` `isolateRow`；`TestImportPartialBatchKeepsGoodRowsAndIsolatesBad` |
| 二次导入不能把同一错误洗掉 | 旧隔离行按旧 RowKey 永久留痕（仅显式 `ResolveIsolated` 改状态）；保留字节重跑解码必现同一错误；同 `SubmitKey` 重放原结果 | `TestImportPartialBatch...`、`TestDuplicateSubmissionNeverCreatesSecondResult` |
| 本地 mock 重现异常编码与重复主键 | `internal/mock/mock.go` 确定性写入 GBK `C4 E3 BA C3`、截断序列 `E4 B8` 和两行 `FB-0001` | `internal/mock/mock_test.go` `TestMockReproducesBadEncodingAndDuplicatePK` |
| 修复结果及校验值按批次固定到 JSON | `internal/manifest/manifest.go` 写出每批次一个 JSON：尝试结果、旧→新映射、各文件/原始字节 SHA-256、自封印 `manifest_sha256`；`verify` 重算 | `artifacts/batches/batch-20261208-0003.json`；`internal/manifest/manifest_test.go` |
| 错误行不整批回滚、不丢成功行 | 逐行校验、逐行提交（存储立即持久化）；好行入库，坏行进隔离区，批次状态为部分成功计数 | 首次导入 `committed=3 quarantined=5`；CLI 测试断言 8 个主键最终各一份 |
| 规则版本决定隔离哪些行 | `internal/rules/rules.go` 版本化策略表（`isolate`/`reject`），每条隔离记录盖 `rule_version`；v1 全隔离、v2 重复主键拒绝 | `TestRuleVersionDecidesWhichRowsAreIsolated` |
| 修复后只重试失败项 | `repair` 只选取该尝试下 `decision=quarantine && status=open` 的隔离项，依据 `fixes.csv` 生成只含这些行的 `retry.csv`；`retry` 只导入它 | `TestRepairRetriesOnlyFailedItems...`、`internal/cli/cli_test.go` |
| 重复提交不产生第二份入库结果 | 提交级 `SubmitKey` 账本（默认 `batch|purpose|source-sha16`）+ 进程内 per-key 锁 + 存储主键唯一索引兜底；`FileStore` 原子 JSON 持久化，支持跨进程重放 | `TestDuplicateSubmissionNeverCreatesSecondResult`（跨进程重开存储 + 12 并发）、`TestStoreUniquePrimaryKeyBackstop`、`-race` |

## 包结构

- `internal/model`：领域类型、RowKey/校验和规范化
- `internal/encodingx`：严格 UTF-8 解码与无损预览
- `internal/csvx`：按物理行切分且保留原始字节的 CSV 读取
- `internal/validate`：列数/编码/必填/主键格式校验（导入与修复共用）
- `internal/rules`：版本化隔离策略（v1/v2）
- `internal/store`：`Store` 接口、内存实现、原子 JSON 文件实现、KeyLocker
- `internal/pipeline`：导入/重试流水线、逐行提交与隔离、幂等账本
- `internal/repair`：修复指令解析、重试包构建、新旧行号映射
- `internal/manifest`：批次 JSON 清单、封印与校验
- `internal/mock`：确定性异常夹具生成器
- `internal/cli` + `cmd/batchimport`：命令行编排

## 说明

- 模块声明 `go 1.24`，仅使用 Go 标准库，无第三方依赖，离线即可 `go test ./...`。
- 幂等的最终防线是存储层主键唯一索引：即使绕过提交账本重复写入，
  第二个相同主键提交也会返回 `ErrDuplicatePK` 并按规则隔离，不会出现第二份记录。
- `verify` 会重算清单自封印、`import/rules/fixes/retry` 文件摘要和全部原始证据摘要，
  并交叉核对清单中每个 `committed` 行在存储中存在且校验和一致。
