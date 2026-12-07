# 小组项目贡献证据工作台

仅使用 Go 1.24 标准库实现的本地贡献证据工具。它把提交、评论和会议记录组织成贡献图，同时把“可见活动”和“实际产出”分开保存，避免用提交次数直接替代贡献判断。

## 核心规则

- 提交、评论、会议记录是**可见活动**，只作为上下文，不作为实际产出证据。
- 代码、测试、设计、文档等是**实际产出证据**；只有 `verified` 证据计入 `verified_impact`。
- 报告按已核验产出影响排序，但每名成员仍保留完整证据清单。活动计数不会单独决定排名。
- 成员申诉新增材料后，只重算材料指向的任务；其他任务图的版本不变。
- 人工裁决前先保存相关任务的原始图快照；裁决后当前图仍保留全部旧节点和边，不删除、不隐藏被拒绝证据。
- 成员退出时保留全部历史活动和产出，只重算其关联任务；未完成任务标记为 `needs_reassignment`。
- 所有申诉、材料、贡献图、原始图快照和裁决都写入同一个 JSON 工作区文件。
- 匿名活动由本地 mock 生成，不访问网络；相同 seed 和计划可复现。

## 数据模型

`data/project.json` 的主要字段：

| 字段 | 含义 |
| --- | --- |
| `members` | 成员及 `active` / `left` 状态 |
| `tasks` | 任务、负责人、参与者和 `needs_reassignment` 状态 |
| `activities` | commit / comment / meeting 活动，含匿名标记和来源 |
| `outputs` | 实际产出证据，含定位、影响分和 `proposed` / `verified` / `rejected` 状态 |
| `graph.tasks` | 每个任务的贡献图：节点、边、修订号、重算原因和成员汇总 |
| `appeals` | 申诉、申诉材料和材料映射出的产出证据 |
| `adjudications` | 人工裁决、逐材料结论和 `original_graphs` 原始图快照 |
| `audits` | 操作审计记录 |

每个任务图都包含两类可追溯路径：

- `member -> activity -> task`：可见活动路径，边类型为 `performed_commit`、`performed_comment`、`performed_meeting` 等。
- `member -> output_evidence -> task`：实际产出路径，边类型为 `produced_output`、`output_on_task`。

申诉材料会生成一条 `proposed` 产出证据。人工裁决后才变为 `verified` 或 `rejected`，但证据节点和边始终留在图中。

## 运行

```bash
go test ./...
go run ./cmd/demo
```

演示会写入：

- `data/project.json`：完整工作区、贡献图、申诉、裁决和图快照。
- `data/report.json`：按任务汇总的证据报告。

演示数据中 Alice 在 API 任务有 18 次提交，Bob 只有 3 次；Bob 的两项已核验产出影响为 9，Alice 为 1，所以报告以 Bob 的实际产出排在前面，同时仍显示 Alice 的活动数量。

## CLI

根参数 `-file` 必须放在命令之前，默认是 `data/project.json`。

```bash
go run ./cmd/contrib -file /tmp/team.json init -name "Group project"
go run ./cmd/contrib -file /tmp/team.json member-add -id m1 -name Alice
go run ./cmd/contrib -file /tmp/team.json member-add -id m2 -name Bob
go run ./cmd/contrib -file /tmp/team.json task-add \
  -id t1 -title "API" -assignee m1 -participants m1,m2
go run ./cmd/contrib -file /tmp/team.json activity-add \
  -id c1 -member m1 -task t1 -kind commit -anonymous -alias anon
go run ./cmd/contrib -file /tmp/team.json output-add \
  -id o1 -member m2 -task t1 -kind code \
  -title "API implementation" -locator src/api.go -impact 5 -status verified
go run ./cmd/contrib -file /tmp/team.json report
```

常用命令：

| 命令 | 作用 |
| --- | --- |
| `show` | 输出完整工作区 JSON |
| `report` | 输出按任务分组的证据报告 |
| `graph -task t1` | 查看单个任务的贡献图 |
| `recalc -tasks t1,t2 -reason "..."` | 只重算指定任务 |
| `mock-activity -input plans.json -seed 42` | 用本地 mock 生成匿名活动 |
| `appeal-create` / `appeal-material` | 创建申诉并追加材料 |
| `adjudicate -input ruling.json` | 人工裁决并保存原始图快照 |
| `member-leave -id m1` | 退出成员并只重算关联任务 |

### 申诉与裁决示例

```bash
go run ./cmd/contrib -file /tmp/team.json appeal-create \
  -id a1 -member m1 -statement "missing test evidence"
go run ./cmd/contrib -file /tmp/team.json appeal-material \
  -appeal a1 -task t1 -kind test \
  -title "Compatibility tests" -locator tests/compatibility_test.go -impact 3
```

`appeal-material` 只返回并重算 `t1`。随后用人工裁决请求：

```json
{
  "id": "adj1",
  "appeal_id": "a1",
  "reviewer": "human-reviewer",
  "notes": "Artifact inspected",
  "rulings": [
    {
      "material_id": "material-001",
      "outcome": "verified",
      "impact": 3,
      "reason": "evidence matches the task"
    }
  ]
}
```

```bash
go run ./cmd/contrib -file /tmp/team.json adjudicate -input ruling.json
```

裁决对象会写入 `adjudications`，其中 `original_graphs[t1]` 是裁决前的完整图；`graph.tasks.t1` 是裁决后的图，旧证据仍在。

### 本地匿名活动

`mock-activity` 的输入是一个计划数组，所有时间、别名和活动数量都在本地生成：

```json
[
  {"member_id": "m1", "task_id": "t1", "commits": 8, "comments": 2, "meetings": 1}
]
```

```bash
go run ./cmd/contrib -file /tmp/team.json mock-activity \
  -input plans.json -seed 42 -start 2026-12-01T00:00:00Z
```

生成记录带 `source: "local-mock"`、`anonymous: true` 和稳定的 `anonymous_as` 别名，内部 `member_id` 仍用于关联贡献图。

## 目录

- `internal/domain`：持久化数据模型。
- `internal/graph`：按任务构建贡献图、证据汇总和报告。
- `internal/service`：成员、任务、证据、申诉、裁决、退出操作。
- `internal/mockdata`：本地、确定性、匿名的活动生成器。
- `internal/store`：JSON 原子读写。
- `cmd/contrib`：操作工作区的 CLI。
- `cmd/demo`：覆盖全部关键约束的端到端演示。

写入采用同目录临时文件、`fsync` 后原子替换，避免进程中断留下半个 JSON。
