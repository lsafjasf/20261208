# 负荷冲击下的预测版本与人工审批

天气突变、排班调整、检修计划都会改变能源负荷，单看历史曲线容易误判。
本项目用 Go 1.24 标准库实现一套带版本继承、人工审批与撤销留痕的负荷预测服务，
本地 mock 提供负荷冲击，预测继承关系与人工审批分别写入独立 JSON 文件。

## 业务规则

- 本地 mock 生成三类负荷冲击：天气突变、排班调整、检修计划，冲击叠加到逐小时实际观测。
- 数据版本用于比较“假设”（某个预测版本的曲线与区间）和“实际”（已入库观测），输出 MAE、最大偏差与区间越界点数。
- 人工调整前后的区间都保留：审批记录同时保存 `beforeInterval` 与 `afterInterval`。
- 新观测只更新未锁定曲线，每次更新生成新版本，并在继承说明中写清父版本、吸收的观测与关联冲击。
- 审批会锁定曲线；锁定后新观测仅入库，不再产生预测版本。
- 审批修改预测区间后曲线保持锁定，未锁定语义下的更新规则不变；每次版本变化都有继承关系条目。
- 撤销审批不会删除历史，而是在审批锁定版本之后追加一个新的锁定版本（`source=revocation`），区间恢复到审批前，并在审批记录上写撤销留痕。

## 目录结构

- `internal/domain`：区间、预测版本、观测、审批记录、继承条目等领域类型。
- `internal/mock`：本地负荷冲击源、确定性噪声、基线序列与实际观测构造。
- `internal/forecast`：引擎，负责建版、观测重算、审批锁定、撤销与版本对比。
- `internal/store`：JSON 文件存储，原子写（临时文件 + rename），重启可恢复。
- `cmd/loadforecast`：CLI，演示完整生命周期并提供查询命令。

## JSON 产物

数据目录默认是 `./data`，各聚合分文件保存：

- `versions.json`：全部不可变预测版本。
- `lineage.json`：预测继承关系（父子版本、来源、说明）。
- `approvals.json`：人工审批与撤销留痕。
- `observations.json`：实际负荷观测。
- `state.json`：每条曲线的最新版本与锁定状态、版本计数器。

## 运行

```bash
go test ./...
go run ./cmd/loadforecast -data ./data demo
go run ./cmd/loadforecast -data ./data shocks
go run ./cmd/loadforecast -data ./data state feeder-north-01
go run ./cmd/loadforecast -data ./data compare 1
```

`demo` 依次演示：建基线 → 两批观测驱动未锁定曲线逐版继承 → 人工审批调整区间并锁定
→ 锁定后观测只入库 → 假设/实际偏差对比 → 撤销审批生成新锁定版本 → 撤销后仍锁定。

实现仅依赖 Go 标准库（`encoding/json`、`os`、`sync`、`time`、`math` 等），无第三方模块。
