# snapstudy

可复现的研究报告治理工具：数据切片、快照、主张与报告版本全部以 JSON 文件落盘，
仅使用 Go 1.24 标准库（`go 1.24`，无第三方依赖）。

## 需求与实现映射

| 规则 | 实现位置 |
| --- | --- |
| 切片撤掉后旧趋势不得继续引用，结论必须可复现 | `engine/invalidate.go`：撤回切片的旧主张标记 `invalidated`，原始数字保留 |
| 主张、方法、时间窗绑定同一快照 | `domain/snapshot.go` 的 `Claim` 记录 `snapshotId`、`method`、`window`、`sliceVersion` |
| 标准库只重开相关结论 | `engine/report.go`：仅为新版本/新切片重算主张，未受影响主张从上一版报告原样携带 |
| 新增样本不得回填旧报告 | 切片追加生成新版本（`supersedes` 链），报告永远新建版本，旧报告文件只读不写 |
| 删除切片的数字不能靠重新估算伪装成同一结论 | 撤回只置 `withdrawn` 标志；冻结快照排除撤回切片，禁止对其生成新主张 |
| 冲突趋势在本地 mock 中重放 | `engine/replay.go` + `replay-mock` 命令，在系统临时目录自包含运行 |
| 切片来源与人工修订一并进入 JSON | `domain/types.go`：`Slice.source` 与 `Slice.revisions` 同文件，修订只追加不改写 |

## 目录结构

- `internal/domain`：切片、快照、主张、报告的数据模型。
- `internal/store`：JSON 文件存储、原子写、SHA256 内容寻址与血缘索引。
- `internal/engine`：趋势计算（`ols-slope-v1`）、快照冻结、报告构建、撤回失效、mock 重放。
- `cmd/snapstudy`：命令行入口。

运行期数据目录由 `SNAPSTUDY_DIR` 指定（默认 `./data`），布局：

```
slices/      每个切片一个 JSON（含 source、revisions、withdrawn）
snapshots/<id>/slices/   冻结时的切片字节副本
snapshots/<id>/snapshot.json
claims/      不可变主张（状态可更新，数值不重算）
reports/     版本化报告
index.json   序列号、报告版本链、指标到主张的索引
```

## 命令

```bash
go build ./...

# 收录切片 -> 冻结快照 -> 构建报告
snapstudy slice-add m1 2026-01-01 2026-02-01 csv file://a.csv \
  'p=2026-01-01:1,p=2026-01-02:2,p=2026-01-03:4'
snapstudy snapshot-freeze
snapstudy report-build snapshot-1 v1

# 新增样本：生成切片新版本与报告新版本，旧报告不变
snapstudy slice-append slice-1 csv file://b.csv 'p=2026-01-04:2,p=2026-01-05:0'
snapstudy snapshot-freeze
snapstudy report-build snapshot-2 v2

# 人工修订（追加式，保留旧值）
snapstudy slice-revise slice-1 analyst@x 'typo fix' 2026-01-02 20

# 撤回切片 -> 相关主张失效 -> 校验旧快照仍可复现
snapstudy slice-withdraw slice-2 'source retracted'
snapstudy snapshot-freeze
snapstudy report-build snapshot-3 v3
snapstudy snapshot-verify snapshot-1

# 本地 mock 重放趋势反转冲突（临时目录，不碰真实数据）
snapstudy replay-mock
snapstudy report-history
```

## 测试

```bash
go test ./...
```

测试覆盖：快照绑定、报告版本化与禁止回填、撤回失效与历史保留、冲突检测与只更新受影响主张、
修订只追加、时间戳防覆盖、快照哈希校验、本地 mock 重放。
