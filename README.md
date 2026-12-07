# 20261208 无障碍测验校验

仅使用 Go 1.24 标准库实现的键盘 + 读屏测验校验工具。

## 目录

- `mock/keyboard_steps.json`：本地 mock 的键盘/读屏操作步骤，测验回放以此为准。
- `mock/quiz_*.json`：题卷 mock，分别是可发布新卷、含阻断问题的新卷、保留原设置的旧题卷。
- `internal/quiz/`：一致性、无障碍、键盘回放模拟与聚合校验逻辑。
- `reports/`：运行后生成的 JSON 报告。

## 校验规则

- 标签、选项与答案必须一致（答案须在选项中、correct 标记与答案列表对齐、单选/多选基数正确）。
- 仅有题干不够：题型说明与替代键盘/读屏交互必须完整，时间限制与提示必须可读。
- 图片题缺少文字描述时阻止发布（`A11Y_IMAGE_WITHOUT_DESCRIPTION`）。
- 替换交互方式后回归验证：纯键盘路径必须能复现同一答案并到达提交。
- 旧题卷保留原运行设置，不套用新的无障碍发布门禁。

## 运行

```bash
go test ./...
go run .
```

新卷存在阻断问题时进程以非零码退出。报告写入：

- `reports/completability.json`：答案可完成性、键盘/读屏回放轨迹与问题清单。
- `reports/legacy_run_configs.json`：旧题卷保留的原运行配置快照。
- `reports/revision_reasons.json`：修订原因与是否阻止发布。
