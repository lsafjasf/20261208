# 20261208

Repository initialized for 20261208.

## 并发安全、可去重的确定性提交服务（occstore）

解决“同版本读后修改导致静默覆盖”和“断线重试重复扣减”两类问题：

- 乐观并发控制（版本号 CAS）：版本不符返回可识别的 `409 conflict`，静默覆盖为 0。
- 持久幂等键：同键终态结果原样回放，mutator 恰好执行一次，重复副作用为 0；重启后仍生效。
- 单 writer + 组提交：一批请求共享一次 `fsync`，有界队列/索引/指标控制内存与延迟。
- 崩溃恢复：CRC 校验 WAL + 原子快照 + checkpoint，支持 `kill -9` 后状态与去重完整恢复。

实测（ext4，256 并发 / 4 万请求）：吞吐约 2.6 万 req/s、客户端 p99 41ms、峰值 RSS 57MB、
0 个队列拒绝；5000 个同幂等键并发请求仅产生一次扣减。

### 目录结构

- `internal/storage`：WAL、快照、OCC、幂等索引、组提交与恢复。
- `internal/service`：账户/余额扣减业务语义。
- `internal/httpapi`：HTTP 路由与状态码映射。
- `cmd/server`、`cmd/loadtest`：服务端与压测/正确性验证工具。
- `docs/DESIGN.md`：架构、正确性不变量、资源边界与实测数据。

### 快速开始

```bash
go test -race ./...
go run ./cmd/server -addr=:8080 -data-dir=./data
# 另一个终端
go run ./cmd/loadtest -base=http://127.0.0.1:8080 -concurrency=128 -requests=20000
```

### 手动调用

```bash
curl -s -XPOST localhost:8080/accounts -H 'Idempotency-Key: c1' \
  -d '{"account_id":"acct","amount":100}'
curl -s -XPOST localhost:8080/accounts/deduct -H 'Idempotency-Key: d1' \
  -d '{"account_id":"acct","amount":30,"expected_version":1}'
# 用相同 Idempotency-Key 重试任意次，余额只扣一次
curl -s localhost:8080/accounts/acct
```
