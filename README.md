# groupdep — 学生退选后的组内依赖逐项拆分工具（Go 1.24 纯标准库）

小组依赖关系先由本地 mock 提供（`seeddata/mock.json`，嵌入二进制）。学生
`m-zhao` 退选后，遗留在小组任务与共享笔记里的 9 条依赖关系被逐项拆开：
不删除账号、不整包转移，每条依赖都必须作出 **保留 / 归档 / 移交** 处置；
未确认的移交与原权限去向在 JSON 台账中持续阻塞门禁。全部实现仅使用
Go 1.24 标准库（`encoding/json`、`crypto/sha256`、`embed`、`os`、
`path/filepath`、`sort`、`strings`、`time` 等），零第三方依赖。

## 需求与实现逐项对应

| 需求要点 | 实现位置与行为 |
| --- | --- |
| 依赖先由本地 mock 提供 | `seeddata/mock.json`（5 成员 / 4 任务 / 3 笔记 / ACL / 依赖边 / 引用边）经 `//go:embed` 内嵌；`groupdep seed -dir data` 原样写入 `data/mock.json`，已存在则拒绝覆盖 |
| 退选后逐项拆开，不能简单删除账号 | `analysis.go` `BuildItems` 从 mock 推导 9 个 `DependencyItem`（笔记 5 + 任务 4）与 5 条 `PermissionDestination`；`withdraw` 只登记 `WDR-m-zhao` 且 `account_retained=true`，成员账号与 mock 快照原样保留 |
| Go 1.24 标准库找出受影响成员和任务 | `analysis.go` `BuildImpactReport` 计算 5 名受影响成员及逐条理由、4 个受影响任务与反向依赖传递链（T-02→T-03→T-04，深度 1/2）、3 份受影响笔记；`impact` 输出文本报告与 `impact.json` |
| 允许保留、归档或移交 | `resolve keep\|archive <ID...>` 与 `resolve transfer <ID> -to <成员> [-key KEY]`；每种处置写入 `dispositions.json` 并联动 `permission-destinations.json`，已处置项改判会被拒绝 |
| 已完成内容不回退 | T-01 为 `completed` 且被保留；`VerifyReport.CompletedPreserved` 只统计已保留的完成项；任何处置都不改写任务状态/完成记录 |
| 移交完成前接收人只能查看不能代办 | `access.go` `Check` 对 pending 移交的接收人：`view` 放行，`edit/complete/assign/comment` 一律返回精确拒绝；原关系方在确认前仍保有原权限 |
| 归档材料保持原权限 | `archive` 把整份 ACL 快照写入 `acl_snapshot`；`check` 对归档笔记按快照授权（view 放行），所有写动作返回“材料已归档，写操作冻结”，连 admin 也不例外 |
| 重复提交同一移交不得重复通知或删除 | 幂等键（显式 `-key` 或 `auto:<项>:<接收人>`）经 `sha256(key)[:8]` 派生 `TR-*`；重复提交命中既有单据，仅 `duplicate_submissions+1`，不新增通知、不移动权限；重复确认同样幂等 |
| 通知去重 | 通知以 `transfer-requested:<TR>:<接收人>` / `transfer-confirmed:<TR>:<教师>` 为去重键，ID 为 `NTF-<sha256(键)[:8]>`，写入 `notifications.json`；确认通知知会小组教师 `m-zhou` |
| 未确认移交与原权限去向在 JSON 中继续阻塞 | `verify.go` 汇总三类阻塞（未处置项 / pending 移交 / blocking 去向）；`BLOCKED` 退出码 1，`PASS` 退出码 0；报告可 `-out` 落 JSON |
| 权限在确认后才移动 | `access.go` `effectiveNoteACL` / `effectiveTaskOwnership` 叠加已确认移交：原关系方授权移走、接收人获得同角色；mock 种子保持不变，有效权限由台账推导 |

## 目录结构

```
go.mod                         module groupdep（go 1.24，无第三方依赖）
seeddata/mock.json             本地 mock 种子（与场景台账同源，内嵌进二进制）
model.go                       mock / checklist / 台账 / 报告的 JSON 模型
derive.go                      TR/NTF 确定性 ID 派生与时间戳
mock.go                        embed 种子、成员/任务/笔记查询、角色层级
store.go                       JSON 台账原子写（临时文件+rename，0600）与加载
analysis.go                    9 项拆分、5 条去向、受影响成员/任务/笔记/传递链
verify.go                      门禁报告与阻塞项聚合
access.go                      check 授权矩阵：只读窗口/归档冻结/权限移动
handoff.go                     resolve(keep/archive/transfer) 与 confirm 状态机
render.go                      中文文本报告渲染（与 artifacts/ 转录同排版）
cli.go                         参数解析、子命令分发、JSON 输出
cmd/groupdep/main.go           入口
*_test.go                      5 个测试：全链路生命周期 + 哈希向量 + 冲突/帮助
scripts/replay-scenario.sh    固定 -now 的 23 步确定性回放
scripts/demo.sh                gofmt+vet+test+回放+与 artifacts/ 24 份转录逐字节比对
artifacts/                     本任务的参考转录与 JSON 报告（验收基准，未被程序改写）
```

## 快速开始

```bash
# 需 Go 1.24+（本机用 /home/hj/go124/go/bin/go = go1.24.4 实测；go1.27 同样通过）
go test ./... -count=1
go vet ./...
gofmt -l .

# 一键自检：测试 + 构建 + 固定时钟剧情回放 + 与 artifacts/ 24 份转录逐字节比对
bash scripts/demo.sh

# 或手动构建
go build -o bin/groupdep ./cmd/groupdep
```

`scripts/demo.sh` 结束时打印 `DEMO_RESULT=OK` 与 `[PASS] 24 份转录与 artifacts/ 参考产物逐字节一致`；
回放产物在 `demo-data/`（`data/` 为 JSON 台账，`artifacts/` 为逐步转录，`cap/` 为每步 stdout/stderr/退出码）。

## 命令手册

全局形式：`groupdep <命令> [-dir data] [-now RFC3339] [命令参数]`。
`-dir` 默认为 `data`；`-now` 显式指定时间戳（回放用 `2026-12-08T02:20:04+08:00` 保证
单据号/时间可复现），缺省取本机当前时间的 RFC3339。领域错误输出到 stderr 并以退出码 1 结束，
未知顶层命令退出码 2，门禁 `BLOCKED` 退出码 1、`PASS` 退出码 0。

```bash
groupdep seed -dir data                                   # 写入本地 mock.json
groupdep impact -student m-zhao -dir data -out impact.json # 影响分析（文本到 stdout，JSON 到 -out）
groupdep withdraw -student m-zhao -dir data -now <ts>      # 登记退选 + checklist + 初始化台账
groupdep verify -dir data [-out verify.json]               # 门禁核验

groupdep resolve keep  DI-T-01-OWN DI-N-03-ACL ... -dir data
groupdep resolve archive DI-N-01-OWN -dir data
groupdep resolve transfer DI-T-02-OWN -to m-li -key demo-t02-to-li -dir data
groupdep resolve transfer DI-N-02-OWN -to m-chen -dir data # 缺省键 auto:DI-N-02-OWN:m-chen

groupdep check view     task:T-02 -as m-li -dir data       # ALLOW view task:T-02 as m-li
groupdep check complete task:T-02 -as m-li -dir data       # 确认前接收人 → 拒绝（rc=1）
groupdep check edit     note:N-02 -as m-chen -dir data

groupdep confirm -transfer TR-9a4b09e3 -as m-li -dir data  # 仅接收人本人可确认
groupdep destinations [-json] -dir data
groupdep transfers     [-json] -dir data
groupdep notifications [-json] -dir data
```

## JSON 台账（`<dir>/`）

- `mock.json`：本地 mock 快照（种子，退选/移交都不删改账号与原始关系）。
- `withdrawals.json`：退选记录（`WDR-m-zhao`，`account_retained=true`）。
- `checklist.json`：9 个逐项依赖 + 5 条初始权限去向阻塞快照（不可变清单）。
- `dispositions.json`：每项的 `keep/archive/transfer` 处置轨迹。
- `permission-destinations.json`：5 条原权限去向（`pending→resolved`，
  `kind=retained/archived/transferred`，`blocking` 驱动门禁；归档含 `acl_snapshot`）。
- `transfers.json`：移交单（幂等键、双方、角色、状态、`duplicate_submissions`、
  `notification_ids`、确认轨迹）。
- `notifications.json`：通知 outbox（去重键唯一，请求通知给接收人，确认通知给教师）。
- `verify.json`：最近一次 `verify -out` 的门禁报告。

## 标准剧情结果（与 `artifacts/` 完全一致）

1. 退选 `m-zhao`：9 拆分项（保留 6 / 归档 1 / 移交 2），5 条原权限去向入阻塞台账。
2. 处置前 `verify=BLOCKED`：9 个未处置项 + 5 条去向阻塞。
3. 6 项保留（含已完成 T-01，内容与状态不回退；依赖边/引用边/只读 ACL 原地保留）。
4. 归档 N-01：ACL 原权限快照保留、写操作冻结。
5. 移交 T-02→`m-li`（键 `demo-t02-to-li`，单号 `TR-9a4b09e3`）；同键重复提交返回
   `DUPLICATE`，不重复通知/删除，`duplicate_submissions` 累加。
6. 确认前 `m-li` 对 T-02 仅 `view` 放行，`complete/assign/comment` 被拒；
   `m-chen` 对 N-02 同理（`TR-be965fe8`，自动键）。
7. 待确认时 `verify=BLOCKED`：2 条 `transfer-pending` + 2 条 `permission-destination-blocking`。
8. 非接收人确认被拒；接收人确认后权限幂等移动、教师收到确认通知；重复确认幂等。
9. 终态 `verify=PASS`：待确认 0 / 已确认 2 / 阻塞去向 0 / 已完成保持 1 / 通知 4 条。

## 验证

- `go test ./... -count=1`：5 个测试全绿（含完整 23 步生命周期、精确错误消息、
  哈希向量、幂等计数、权限矩阵与台账终态）。
- `scripts/replay-scenario.sh` 对任意 `groupdep` 二进制做确定性回放；开发期曾用
  参考二进制做差分：23 步 stdout/stderr/退出码与 40+ 边界用例全部一致。
- `scripts/demo.sh` 用 Go 1.24.4 实测通过，并把生成的 24 份转录与本目录
  `artifacts/` 下的参考文件 `cmp` 逐字节比对，结果全部 `SAME`。
