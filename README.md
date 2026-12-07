# 20261208

Repository initialized for 20261208.

## 问卷反馈分析引擎（Go 1.24，仅标准库）

包 `feedback` 实现可持久化的问卷反馈分析引擎，覆盖以下业务规则：

- **多义词本地 mock 展开**：`MockExpander` 仅依据预置义项与上下文线索在本地
  展开（如 `bank` → `bank(river_bank)` / `bank(financial_bank)`），无网络依赖，
  结果确定可重复；展开结果写入每条编码的 `expandedTerms`。
- **撤回时点 / 改码理由 / 重算范围统一写 JSON**：所有操作追加到
  `audit-log.json`（含 `at`、`reason`、`recalcScope`、`skippedLocked`），
  完整状态写入 `feedback-state.json`，均采用临时文件 + rename 原子写。
- **模型升级后旧编码可回看**：编码按版本追加到答卷的 `codings` 历史，
  `UpgradeModel` 只追加新版本，永不覆盖；`CodingHistory` 可随时回看。
- **重算只作用于未锁定组**：`LockGroup` 固化分组统计快照，撤回、改码、
  模型升级遇到锁定组一律跳过并在审计的 `skippedLocked` 记录；`UnlockGroup`
  后按当前口径重建。
- **撤回人员不能重新进入汇总**：撤回即把人员写入持久黑名单，再次
  `AddResponse` 返回 `ErrPersonBlocked`。
- **撤回后不再多算一个人**：撤回为软撤回（`active=false`），答卷移出权重表
  与主题/情绪统计，`headcount` 按去重人员计数立即下降；实体与编码历史保留。
- **编码表与样本权重同步更新**：编码条目与权重行在同一把锁、同一次
  原子持久化中插入或删除，`WeightTotal` 与权重表始终一致。
- **新增答卷只改对应组**：审计 `recalcScope` 明确只包含该答卷所在分组，
  其他分组统计不发生变化。

### 运行

```bash
go test ./...          # 单元测试（10 个用例覆盖全部规则）
go run ./cmd/demo      # 端到端演示，JSON 输出到系统临时目录 feedback-demo/
go vet ./...
```

### 主要 API

- `NewEngine(dir)` / `NewEngineWithClock(dir, clock)`：打开或恢复引擎。
- `AddResponse`、`Withdraw(id, reason)`、`Recode(id, version, topic, sentiment, reason)`、
  `UpgradeModel(newVersion, reason)`、`LockGroup`、`UnlockGroup`。
- 查询：`Stats`、`AllStats`、`CodingHistory`、`Withdrawals`、`IsBlocked`、
  `Weights`、`AuditLog`、`ModelVersion`。
