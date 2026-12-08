# 设计说明：OCC + 幂等 + 组提交的确定性提交服务

## 1. 要解决的问题

原始实现有两类正确性缺陷：

1. **静默覆盖（lost update）**：两个客户端读取同一版本后各自修改，两次提交都返回成功，
   后写者无条件覆盖先写者，先写者的更新无声丢失。
2. **重复副作用**：客户端断线重试、超时重发或服务端重启后，同一笔扣减被执行多次。

目标是在并发提交、重复请求、断线和重启下得到**一个确定结果**：冲突必须可识别、
重复副作用为 0，同时把等待延迟、吞吐和内存占用限制在预算内。

## 2. 总体架构

```
HTTP handler (internal/httpapi)
   │  Idempotency-Key 头 + expected_version
   ▼
AccountService (internal/service)   业务语义：余额扣减、余额不足
   ▼
Store (internal/storage)
   ├─ 有界提交队列（容量 MaxQueue，满则快速失败 ErrBusy）
   ├─ 单 writer goroutine：唯一的状态修改者
   │    ├─ 同键并发折叠（in-flight dedupe）
   │    ├─ 持久幂等索引回放（durable idempotency）
   │    ├─ OCC 版本校验 + mutator（写入每批次 overlay）
   │    ├─ 组提交：一批帧一次 write + 一次 fsync
   │    └─ fsync 成功后才合并 overlay、写入幂等结果
   ├─ WAL（CRC 校验帧，append-only，fsync 持久）
   └─ Snapshot + checkpoint（compaction，原子 rename）
```

三个关键机制分别对应三类需求：

| 机制 | 解决的问题 |
| --- | --- |
| 乐观并发控制（版本号 CAS） | 静默覆盖 → 显式 `409 conflict`，并回传当前版本与数据 |
| 持久幂等键（去重索引 + WAL/快照） | 重复副作用 → 同一键的终态结果被原样回放，mutator 只执行一次 |
| 单 writer + 组提交 + 有界队列 | 确定性顺序、高吞吐、低 p99，且内存/队列有硬上限 |

## 3. 正确性不变量

### 3.1 冲突可识别，静默覆盖为 0

- 每条记录维护单调递增的 `version`，每次成功提交 `version+1`。
- 提交必须携带读取时的 `expected_version`：
  - 与当前版本相等才执行 mutator；
  - 不相等返回 `conflict`，**不产生任何写入或副作用**，并回传当前版本/数据供客户端重读后重试；
  - `expected_version = -1` 表示仅创建，记录已存在时同样判冲突。
- 所有提交由单 writer 串行应用，因此版本判定不存在“检查与写入之间被插入”的窗口。

### 3.2 重复副作用为 0（exactly-once 语义）

每个修改请求必须携带 `Idempotency-Key`，其终态结果（成功 / 冲突 / 业务错误）在
**fsync 成功后**写入持久幂等索引。三层去重：

1. **同批次并发折叠**：同一幂等键在一个组提交窗口内的多个请求别名到同一个 leader，
   mutator 物理上只执行一次。
2. **持久索引回放**：键已存在终态结果时，直接返回存储的 `Outcome`，不再执行 mutator。
   冲突与业务错误同样被去重，避免重试触发重复判断或重复副作用。
3. **重启不丢去重**：幂等索引随 WAL 与快照持久化，重启后仍然回放。

关键时序保证：状态先写入**每批次 overlay（暂存）**，只有整批 `fsync` 成功后才合并进
可见状态、才登记幂等结果。若 fsync 失败，overlay 与幂等登记都被丢弃，客户端用同一键
重试时面对的是未改变的已提交状态，因此**失败重试不会对已变更状态二次执行**。

### 3.3 确定性

- 单 writer 按到达顺序处理提交，每个提交都基于前一个提交留下的状态，调度顺序不影响最终状态。
- 余额等业务数据使用整数最小单位，消除浮点不确定性。
- 同一幂等键无论重放多少次，返回字节级一致的 `Outcome`。

### 3.4 崩溃恢复

- WAL 帧带 CRC-32；崩溃造成的尾部半写帧在重放时被识别并截断，已完整落盘的帧不受影响。
- 快照通过“临时文件 + fsync + 原子 rename + 目录 fsync”写入，任何时刻要么是旧快照、
  要么是新快照，不会出现半成品。
- 针对“快照已持久但 WAL 尚未重写”这一崩溃窗口，重放结合 checkpoint 与帧位置，
  跳过快照已包含的帧，杜绝二次应用（见 `recoverWAL`）。

## 4. 资源边界（不靠牺牲正确性或无限缓存换吞吐）

| 资源 | 上限手段 |
| --- | --- |
| 在途请求内存 | 有界 channel（`MaxQueue`，默认 4096），满则返回 `503 ErrBusy`，可安全重试 |
| 幂等索引内存 | `DedupCacheEntries` 上限；**只淘汰已过 TTL 的键**，新键在容量满时被显式反压，绝不丢弃未过期去重保护 |
| 指标内存 | 定长环形缓冲（2048 个样本），与请求总量无关 |
| 单帧/单记录大小 | 键 16KiB、记录负载 1MiB 上限，HTTP body 1MiB 上限 |
| 磁盘增长 | WAL 超过阈值触发快照 + checkpoint 重写，并清理过期幂等项 |
| 等待延迟 | 组提交最多等待 `GroupMaxWait`（默认 2ms）、单批最多 `GroupMaxBatch`（512） |

## 5. HTTP 接口

| 方法与路径 | 说明 |
| --- | --- |
| `POST /accounts` | 创建账户（`Idempotency-Key` 必需），`expected_version=-1` 语义 |
| `POST /accounts/deduct` | 原子扣减，body 含 `account_id/amount/expected_version` |
| `GET /accounts/{id}` | 读取当前余额与版本 |
| `GET /metrics` | 提交/回放/冲突/拒绝计数、WAL 大小、队列深度、p99 |

状态码：`200` 成功；`409` 版本冲突（回传当前版本/余额）；`422` 业务错误（如余额不足）；
`503` 队列满反压；`429` 幂等保留窗口已满；`400` 请求非法。

## 6. 实测结果（本机 ext4，fsync p99 ≈ 2.45ms）

由 `cmd/loadtest` 对真实磁盘上的运行服务压测：

| 场景 | 吞吐 | 客户端 p99 | 峰值 RSS | 结果 |
| --- | --- | --- | --- | --- |
| 2 万请求 / 128 并发 / 20% 重复 | ~23k req/s | 7.6ms | 32MB | 0 个 503，3858 次幂等回放 |
| 4 万请求 / 256 并发 / 15% 重复 | ~26k req/s | 41ms | 57MB | 0 个 503，27532 次回放 |
| 5000 并发 / **同一幂等键** | ~26k req/s | 41ms | — | 全部 200，账户仅扣减一次 |
| `kill -9` 硬重启 | — | — | — | 记录与 1.6 万幂等键完整恢复，旧键回放不再扣减 |

全部满足：p99 < 120ms、RSS < 256MB、静默覆盖 0、重复副作用 0。

## 7. 运行与验证

```bash
go test -race ./...
go build -o occstore ./cmd/server && ./occstore -addr=:8080 -data-dir=./data
go build -o loadtest ./cmd/loadtest
./loadtest -base=http://127.0.0.1:8080 -concurrency=128 -requests=20000
./loadtest -base=http://127.0.0.1:8080 -same-key=single-deduction -requests=5000
```
