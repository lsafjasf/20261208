# smokecheck

发布后只读烟雾检查与放行门禁。核心约束：

- 探测只允许 `GET` / `HEAD`，由 Go 1.24 标准库执行，无第三方依赖。
- 基线必须来自同 `service + version` 的上一轮检查；旧版本结果只写入对照，不参与门禁。
- 超时、业务失败、传输错误、延迟超预算分别归类计数。
- 只有成功回执才允许扩大流量；无回执、回执未签发、回执被修改、基线证据不符都会拒绝扩流。
- 运行结果、基线对照、放行回执、失败步骤、回滚条件分别保存为 JSON。

## 快速开始

先构建二进制（`go run` 会把非零退出码折叠为 1，验证门禁退出码时请使用二进制）：

```bash
go build -o /tmp/smokecheck ./cmd/smokecheck
```

终端一，启动本地 mock（异常样例也由它提供）：

```bash
/tmp/smokecheck mock -addr 127.0.0.1:18080 -version v2.0.0
```

终端二，演示版本隔离：

```bash
# 为 v1.0.0 建立基线和成功回执
/tmp/smokecheck seed  -config examples/check-v1.json -out artifacts/demo
/tmp/smokecheck check -config examples/check-v1.json -out artifacts/demo

# v2.0.0 没有同版本基线：失败，但会把 v1.0.0 作为 old_versions 写入对照
/tmp/smokecheck check -config examples/check-v2.json -out artifacts/demo

# 为 v2.0.0 建立基线后再检查：通过并签发回执
/tmp/smokecheck seed  -config examples/check-v2.json -out artifacts/demo
/tmp/smokecheck check -config examples/check-v2.json -out artifacts/demo

# 回执有效：允许把流量从 10% 扩到 50%
/tmp/smokecheck gate -receipt artifacts/demo/receipt.json \
  -current-traffic 10 -target-traffic 50 -out artifacts/demo
```

异常样例：

```bash
/tmp/smokecheck check -config examples/check-anomalies.json -out artifacts/demo-anomalies
```

该命令退出码为 `2`。`failures.json` 会分别标记 `timeout` 和 `business_failure`，
`rollback.json` 会单独列出回滚条件。

## 工件

每次检查写入 `<out>/`：

| 文件 | 内容 |
| --- | --- |
| `run.json` | 本轮探测明细、汇总、通过状态与原因 |
| `baseline-comparison.json` | 同版本基线逐项对照；`old_versions` 仅对照且 `used_for_gate=false` |
| `failures.json` | 失败步骤与门禁失败项，超时/业务失败分别有独立字段 |
| `rollback.json` | `should_rollback` 和独立回滚条件 |
| `receipt.json` | 放行回执；失败轮次也会写文件，但 `issued=false` |
| `baselines.json` | 持续追加的检查历史，按 `service + version` 选择基线 |
| `gate-decision.json` | 仅在 `gate -out` 指定目录时写入 |

## 基线与门禁规则

1. `check` 查询同 `service + version` 的最新上一轮尝试；没有则 `baseline_missing`。
2. 上一轮必须健康，否则 `previous_attempt_unhealthy`。失败轮次不会签发回执，也不会让更早的健康基线继续“兜底”。
3. 其他版本只进入 `old_versions`，始终 `used_for_gate=false`。
4. `seed` 只建立同版本基线，不签发回执；seed 失败同样记录失败步骤。
5. `gate` 校验回执校验和、成功计数、版本、基线版本与基线运行 ID，并尽量核对同目录的 `run.json` 与 `baselines.json`。
6. 门禁拒绝时 `traffic.expanded=false`，当前流量不变；成功时才允许按目标比例扩流。

## 退出码

| 码 | 含义 |
| --- | --- |
| `0` | 检查通过 / 允许扩流 |
| `2` | 检查未通过 |
| `3` | 门禁拒绝，不得扩大流量 |

`1` 用于配置读取、写文件等运行错误。

## 本地 mock 接口

| 路径 | 行为 |
| --- | --- |
| `GET/HEAD /healthz` | 200，返回 `status=ok` 和版本 |
| `GET/HEAD /api/orders` | 200，业务成功 |
| `GET/HEAD /api/business-error` | 200，但 body 带业务错误码 `40901` |
| `GET/HEAD /api/error-500` | 500 |
| `GET/HEAD /api/slow` | 延迟 500ms，用于触发客户端超时 |

## 验证

```bash
go test ./...
go vet ./...
```
