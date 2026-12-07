# 评分规则版本治理

这是一个 Go 1.24 标准库实现，用于演示评分规则调整时的安全重评流程：

1. 先校验维度重叠、证据缺口、阈值结构和教师调整引用。
2. 新规则先跑隐藏样本，全部与预期分数区间和及格结论一致后才放行。
3. 放行后只重评受规则差异影响的答卷。
4. 人工评分和已确认的历史结果不会被自动重评覆盖。
5. 阈值、教师调整和隐藏样本写入同一个版本包，临时文件写完后再原子替换。
6. 撤回时恢复目标版本包和重评前结果快照，并在 JSON 中记录文件 SHA-256 依据。

## 快速开始

```bash
go test ./...
go run ./cmd/grader demo
```

`demo` 使用本地确定性 mock，不访问网络，也不会修改 `artifacts/workspace.json`。默认会重置 `artifacts/version-store`。

成功时的关键输出：

```text
preflight=true hidden_consistent=true class_decision=reevaluated_affected_answers_only rollback_checks=true
```

## 产物

- `artifacts/grading-evidence.json`：完整运行报告，合并预检、隐藏闸门、局部重评和撤回证据。
- `artifacts/hidden-sample-results.json`：每个隐藏样本的预期区间、实际分、及格结论和一致性原因。
- `artifacts/rollback-evidence.json`：撤回前后的版本、恢复的 rubric、人工记录及快照哈希。
- `artifacts/mock-dataset.json`：不同质量班级答卷与隐藏样本。
- `artifacts/version-store/versions/*.json`：成组保存的规则版本。
- `artifacts/version-store/snapshots/*.json`：应用新规则前的结果快照。
- `artifacts/version-store/current.json`：当前激活版本指针。

## Mock 场景

本地 mock 覆盖 `优秀`、`良好`、`良好拓展`、`及格边缘`、`薄弱`、`待改进` 六档质量。示例规则只提高 `extension`（拓展迁移）维度权重，因此受影响的班级答卷只有：

```text
A01, A02, A04, A06, A07
```

其中：

- `A02` 是人工评分，保持 `84` 分。
- `A06` 是已确认历史结果，保持重评前分数和 `v1` 版本。
- `A03/A05/A08` 不受受影响维度影响，保持原结果。
- 只有 `A01/A04/A07` 的自动分被更新。

隐藏样本包含优秀、良好、薄弱、边缘和待改进答卷；实际结果同时匹配分数区间与及格结论后，才允许进入班级重评。

## 命令

```bash
go run ./cmd/grader demo -h
go run ./cmd/grader mock -out artifacts/mock-dataset.json
```

`demo` 的 `-store`、`-report`、`-hidden`、`-rollback`、`-mock` 参数都可改输出路径。`-reset=false` 可保留已有版本库。

## 代码结构

- `grader/validate.go`：预检、维度重叠和证据缺口。
- `grader/grade.go`：确定性评分与隐藏样本一致性判定。
- `grader/engine.go`：规则差异、受影响答卷识别、人工/确认结果保护。
- `grader/store.go`：版本包、快照和当前指针的原子持久化。
- `grader/demo.go`：端到端编排。
- `grader/mock.go`：本地质量答卷生成。

依赖保持为零，仅使用 Go 标准库。
