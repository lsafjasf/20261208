# coursehandover — 课程负责人交接系统（Go 1.24 纯标准库）

课程负责人交接不是把一个任务包整包扔给接收人：未做素材、待处理勘误、审批事项
各有职责角色；交接可能被重复提交、被并发进程同时发起；接收人可能在确认前被
回收权限。本项目用 Go 1.24 标准库（`encoding/json`、`crypto/sha256`、
`syscall.Flock`、`os`、`sync`、`text/tabwriter`、`flag` 等，**零第三方依赖**）
把这些规则做成可执行、可测试、可留痕的闭环。

## 需求与实现逐项对应

| 需求原文要点 | 实现位置与行为 |
| --- | --- |
| 操作范围由 Go 1.24 标准库校验 | `go.mod` 声明 `go 1.24`，仅 import 标准库；`handover/scope.go` 的 `Authorize` 用角色/权限矩阵校验 6 类操作，`CanTransitionItem` 校验事项状态机；`go vet ./...`、`gofmt -l`、`go test` 均以 go1.24.4 实测通过 |
| 重复交接保持幂等 | `HandoffRequest.Key` 为幂等键，缺省时由请求规范化内容 SHA-256 派生（`model.go` `deriveKey`）；`Service.Apply` 在锁内先按键查 `handoffs.json`，命中即返回原单与 `Replayed=true`，不新增单据/事件；同键并发 3 协程测试 `TestSameKeyConcurrentIsIdempotent` |
| 未确认事项继续阻塞 | 事项状态 `pending` 即阻塞；`Service.CompleteHandoff` 发现 `PendingItems` 返回 `*PendingError` 并列出 ID，CLI 退出码 3；demo 在 6 项与仅剩 `t-app-2` 两个时点各演示一次阻塞 |
| 接收人被移除权限后，未确认交接项自动退回原负责人 | `revoke.go` `RevokeUser` 回收权限后对账：凡 `ToOwnerID=被回收用户` 且 `active` 的交接单，所有 `pending` 事项迁为 `returned`，`ReturnedTo=原负责人 FromOwnerID`，写 `ReturnRecord` 与 `item.returned` 事件，交接单置 `returned`、生效记录置 `rolled_back`；重复回收幂等 |
| 已完成审批保留回执 | 审批走 `Service.ApproveItem`，生成绑定要素 SHA-256 的 `Receipt`（`NewReceipt`/`Verify`），事项置 `approved`；退回只迁移 `pending` 项，`approved` 项与回执原样保留，重启后仍验签通过（`TestApproveReceiptPersistsAndVerifiesAcrossRestart`、`TestRevocationReturnsPendingAndKeepsReceipts`） |
| 并发交接只允许一个进程生效 | 双层互斥：`Store.withTransaction` 内 `sync.Mutex`（进程内）+ `handover/lock.go` 对 `handoff.lock` 的 `syscall.Flock(LOCK_EX)`（跨进程，崩溃自动释放）；裁决依据 `effective-handoff.json` 中每课程唯一 `EffectiveRecord`，不同键竞争只有一个成功，败者写 `conflicts.json` 与 `handoff.conflict_rejected` 事件。`TestCrossProcessSingleEffective` 重新拉起两个测试二进制进程实测；`scripts/concurrency-check.sh` 用两个真实 CLI 进程复现 |
|  素材 / 勘误 / 审批按职责拆开，不整包推给接收人 | `split.go` `LaneCatalog` 固定三泳道（未做素材→`material_producer`、待处理勘误→`errata_editor`、审批事项→`approver`），`SplitTasks` 按 `Category` 分组并按 mock 名册路由到具体责任人；`validateSplitNotBulk` 强制每事项有职责路由且 `AssigneeID != ToOwnerID`，未知分类返回 `ErrUnknownDuty`。接收人只承担课程负责人统筹，确认/审批由各职责责任人执行（`scope.go` 还校验对应权限） |
| 冲突交接任务从本地 mock 注入 | `mock.go` `MockConflictSource.InjectConflictTasks()` 确定性构造一对同课程、同原负责人、不同接收人（鲍迪/卡罗）、不同任务包的冲突请求；CLI `conflict` 子命令、`demo` 步骤 1 与并发测试均经此注入，无任何外部服务 |
| 权限回收顺序由 JSON 文件保存 | `permission-revocations.json`：`order` 保存固定回收顺序 `approval.approve → errata.review → material.write → course.owner → course.read`，`steps` 按序记录 `seq/order_index/permission/actor/at`，`returns` 记录自动退回 |
| 唯一生效记录由 JSON 文件保存 | `effective-handoff.json`：`records[courseID]` 为该课程唯一 `EffectiveRecord`（交接单、幂等键、双方、状态、令牌、PID、时间）；胜方写入、闭环置 `completed`、失权退回置 `rolled_back` |

## 目录结构

```
go.mod                          module coursehandover（go 1.24，无第三方依赖）
handover/
  types.go                      枚举/权限矩阵常量/用户/课程/任务/回执与哈希
  model.go                      交接单、泳道、生效记录、回收/冲突记录、错误类型、ID 派生
  scope.go                      Authorize 操作范围校验 + 事项状态机
  split.go                      三职责泳道拆分与“禁止整包”不变量
  mock.go                       本地 mock 组织名册、三类事项种子、冲突任务对
  lock.go                       跨进程 flock 锁
  store.go                      JSON 原子写（临时文件+fsync+rename+目录 fsync）、事件台账
  service.go                    Apply/Confirm/Approve/Complete/查询（幂等与裁决）
  revoke.go                     按序回收权限 + 失权自动退回对账
  conflict.go                   多请求并发裁决器
  render.go                     text/tabwriter 中文表格渲染
  cli.go / demo.go              子命令分发与端到端演示
  *_test.go                     22 个测试（含跨进程与 race 场景）
cmd/handover/main.go            CLI 入口
scripts/demo.sh                  vet + test + demo 一键脚本
scripts/concurrency-check.sh    两个真实 CLI 进程并发冲突验证
```

## 存储布局（`<store>/`）

```
org.json                       mock 组织：课程、用户、角色与权限（回收后权限同步更新）
handoffs.json                  全部交接单（泳道、事项、状态、确认/退回轨迹、回执）
effective-handoff.json         唯一生效记录：每课程至多一条 active 记录
permission-revocations.json    权限回收固定顺序 + 执行步骤 + 自动退回记录
conflicts.json                  冲突落败任务记录
events.jsonl                   追加式领域事件台账（applied/confirmed/receipted/
                               revoked/returned/rolled_back/completed/conflict_rejected）
handoff.lock                   flock 跨进程互斥锁文件
```
## 快速开始

```bash
# 需 Go 1.24+（本机验证工具链：/home/hj/go124/go/bin/go = go1.24.4）
go test ./... -count=1          # 22 个测试全绿（含跨进程并发、-race）
go vet ./...                    # 无告警
gofmt -l .                      # 无输出

# 端到端演示：冲突并发 → 幂等 → 职责拆分 → 阻塞 → 确认/回执 → 失权退回 → JSON 留痕
go run ./cmd/handover demo -store ./handover-demo-data
bash scripts/demo.sh            # 等价的一键校验（vet + test + demo）
bash scripts/concurrency-check.sh  # 两个真实 CLI 进程并发提交冲突任务
```

`demo` 会自校验每条不变量并打印 11 行 `[PASS]`；实测转录见
`artifacts/demo-output.txt`，验证汇总见 `artifacts/verification.txt`，
双进程证据见 `artifacts/concurrency-check.txt`。

## 分步命令

```bash
go run ./cmd/handover init -store ./ho-data

# 发起交接（缺省注入 mock 的 6 个三类事项；-tasks 可传入自定义 []WorkTask JSON）
go run ./cmd/handover apply -store ./ho-data \
  -course course-go124 -from u-alice -to u-bob -key handoff-2026-001
go run ./cmd/handover list   -store ./ho-data
go run ./cmd/handover status -store ./ho-data -handoff HO-XXXXXXXXXX

# 仅各职责责任人可确认自己泳道的事项（越权返回退出码 1）
go run ./cmd/handover confirm -store ./ho-data -handoff HO-... -item t-mat-1 -by u-lin
go run ./cmd/handover confirm -store ./ho-data -handoff HO-... -item t-err-1 -by u-zhou
# 审批事项由审批人签发带哈希回执
go run ./cmd/handover approve -store ./ho-data -handoff HO-... -item t-app-1 -by u-wu -comment 同意

# 存在 pending 事项时退出码 3 并列出阻塞项；全部完成后课程 owner 转移给接收人
go run ./cmd/handover complete -store ./ho-data -handoff HO-... -by u-bob

# 管理员按固定顺序回收接收人权限，并自动退回其名下未确认交接项
go run ./cmd/handover revoke -store ./ho-data -user u-bob -actor u-hr

go run ./cmd/handover effective     -store ./ho-data   # 唯一生效记录
go run ./cmd/handover revocations   -store ./ho-data   # 回收顺序与退回记录
go run ./cmd/handover conflicts     -store ./ho-data   # 冲突记录
go run ./cmd/handover conflict      -store ./ho-data   # 注入 mock 冲突对并并发裁决
```

## 演示剧情（与需求逐条对应）

1. `MockConflictSource` 注入冲突对 A（陈岚→鲍迪，6 项）与 B（陈岚→卡罗，7 项），
   两个 goroutine/进程并发 `Apply`：恰好一个写入 `effective-handoff.json`，
   另一个收到 `*ConflictError`（CLI 退出码 2）并落 `conflicts.json`。
2. 用胜方请求原样再申请一次：命中幂等键，返回同一 `HO-*` 单据，事件不重复。
3. 渲染交接单：三条职责泳道与责任人（`u-lin/u-zhou/u-wu`），6~7 个事项全部
   `pending`，没有任何事项指派给接收人。
4. 立即 `complete`：被 `PendingError` 阻塞并列出全部未确认项。
5. 用勘误责任人 `u-zhou` 确认素材项 `t-mat-1`：被范围矩阵拒绝
   （`ErrInvalidScope`）。
6. 素材/勘误事项由各自责任人确认；审批项 `t-app-1` 由 `u-wu` 签发回执
   `RC-*`（SHA-256 哈希验签通过）；保留 `t-app-2` 未确认。
7. 再次 `complete`：仍被 `t-app-2` 阻塞。
8. 管理员对胜方接收人执行 `revoke`：权限按
   `approval.approve → errata.review → material.write → course.owner → course.read`
   的顺序逐项回收（`seq/order_index` 落 JSON）；`t-app-2` 等未确认项自动退回
   原负责人陈岚；`t-app-1` 回执保留且验签通过，已确认事项状态不变；
   交接单 `returned`、生效记录 `rolled_back`。
9. 再次 `revoke` 同一用户：0 新步骤、0 重复退回（幂等）。
10. 存储目录下 7 个 JSON/JSONL/锁文件齐全，demo 内置断言全部通过。

## 关键设计说明

- **幂等键**：显式 `-key` 优先；否则对 `{course,from,to,tasks(排序)}` 规范化
  JSON 取 SHA-256 派生。交接单号由键再哈希派生，同一请求永远得到同一 `HO-*`。
- **并发模型**：所有写事务走 `Store.withTransaction`——先取进程内 `sync.Mutex`，
  再取 `handoff.lock` 的阻塞式 `flock`。因此同进程协程与跨进程 CLI/测试都被
  串行化；冲突裁决在锁内重读最新状态后进行，不会出现双生效或 JSON 交错写。
- **原子持久化**：每个 JSON 先写同目录临时文件、`Sync`、`Rename`，再 fsync
  目录；`events.jsonl` 为追加写并 sync。测试断言无临时文件残留。
- **回执不可变**：回执哈希覆盖 ID/交接单/事项/审批人/结论/意见/审批时间；
  权限回收流程不触碰 `approved` 项，任何时候 `Receipt.Verify()` 可复验。
- **范围校验**：发起交接要求操作人是课程当前 owner 且持 `course.owner`，
  接收人在岗且持 `course.owner`、不能是本人；确认要求 actor 即事项指派责任人
  且持对应泳道权限；审批要求 `approval.approve`；闭环允许原/新负责人或管理员；
  回收仅管理员。

## 验证结果（Go 1.24.4 linux/amd64）

- `gofmt -l .` 无输出；`go vet ./...` 通过。
- `go test ./... -count=1`：`handover` 包 22 个测试全部 PASS，语句覆盖率 79.1%；
  `go test -race ./handover/` 通过；并发用例 `-count=10` 重复稳定。
- 跨进程验证：`TestCrossProcessSingleEffective` 重新拉起两个测试二进制进程
  并发提交冲突对，断言恰好 1 个生效进程、1 个冲突进程，且 JSON 中唯一记录/
  冲突/单据各 1 条；`scripts/concurrency-check.sh` 用编译后的真实 CLI 复现了
  A 胜/B 胜两种调度顺序。
- `go run ./cmd/handover demo` 连续 6 次退出码均为 0，内置 11 项不变量断言全过。
- 另用系统 Go 1.27.4 执行 `go test ./...` 同样全绿（`go.mod` 仍声明 `go 1.24`）。
