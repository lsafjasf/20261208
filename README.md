# 制度审核控制项工作台（policyreview）

Go 1.24、仅标准库。用本地相似条款 mock 演练制度审核中的补证与逐项申诉，
将控制项判定、补证结果和权限依据分别持久化为 JSON。

## 核心规则

- 问题类型分开记录：`missing`（明确缺失）、`insufficient_explanation`
  （解释不足）、`expired_evidence`（证据过期），另有
  `version_mismatch`（控制项/附件版本不符）；不会统一归为“不通过”。
- 评估前检查控制项版本、附件版本、制度版本和附件绑定；版本不符先判
  `version_mismatch`，不会误用旧附件或旧证据。
- 补证必须指定一个控制项和一个附件。只重开并重算该控制项，其他控制项
  的判定、期限、问题状态保持不变。
- 申诉按控制项逐项提交，一条申诉只包含一个 `controlId`。提交角色与裁决
  角色分别校验，依据来自 `control_permissions.json`。
- 申诉成立后只修改目标控制项的判定和补证期限；问题关闭依据写入审计记录，
  其他控制项照常保留。
- 重复扫描使用问题指纹去重。已关闭问题保留关闭状态，不重新计入
  `newIssues`，也不会因旧问题再次出现而改变判定。

## 运行

```bash
go test ./...
go run ./cmd/policyreview drill -dir artifacts
go run ./cmd/policyreview status -dir artifacts
```

`drill` 输出四个文件：

| 文件 | 内容 |
| --- | --- |
| `artifacts/policy_review.json` | 控制项、附件、证据、扫描、申诉与审计事件 |
| `artifacts/supplemental_evidence.json` | 每次补证的结果、影响控制项和前后判定 |
| `artifacts/control_permissions.json` | 每个控制项的补证/申诉/裁决角色与权限依据 |
| `artifacts/policy_review_drill.json` | 演练步骤、前后判定及自动校验结果 |

## CLI

```bash
# 初始化未扫描的 mock 工作区
go run ./cmd/policyreview init -dir /tmp/review

# 扫描并保存
go run ./cmd/policyreview scan -dir /tmp/review -now 2026-12-08T00:00:00Z

# 对单个控制项补证
go run ./cmd/policyreview supplement -dir /tmp/review \
  -control CTL-002 -attachment ATT-002B -actor owner -role policy_owner \
  -covered deletion_process,audit_log -expires 2027-06-30

# 逐项申诉
go run ./cmd/policyreview appeal -dir /tmp/review \
  -control CTL-005 -actor owner -role control_owner \
  -reason "附件内容已确认对应 v2" -deadline 2027-01-15

# 合规经理裁决
go run ./cmd/policyreview decide -dir /tmp/review \
  -appeal APL-0001 -actor manager -role compliance_manager -grant=true
```

## Mock 场景

本地 mock 含五个控制项，其中 `CTL-002` 与 `CTL-005` 是相似删除条款：

| 控制项 | 初始问题 |
| --- | --- |
| `CTL-001` | 证据齐全，通过 |
| `CTL-002` | 附件与证据已过期，`expired_evidence` |
| `CTL-003` | 未覆盖撤回渠道，`insufficient_explanation` |
| `CTL-004` | 没有附件与证据，`missing` |
| `CTL-005` | 附件仍是 v1、控制项已到 v2，`version_mismatch` |

演练依次执行：首次扫描、重复扫描、`CTL-002` 补证、`CTL-005` 逐项申诉、
裁决后再扫描。自动校验确认：重复扫描新增问题为 0；补证只改变 `CTL-002`；
申诉只改变 `CTL-005` 的判定和补证期限；已关闭问题不会被重新计入。

## 代码结构

- `internal/model`：控制项、附件、证据、问题生命周期、申诉和权限模型。
- `internal/review`：版本/附件绑定检查、四类判定、扫描去重。
- `internal/app`：补证、逐项申诉、权限校验和最小范围变更。
- `internal/mock`：相似条款本地 mock 与权限依据。
- `internal/drill`：完整申诉演练和自动校验。
- `internal/store`：三个业务 JSON 文档的原子读写。
- `internal/cli`、`cmd/policyreview`：标准库命令行入口。
