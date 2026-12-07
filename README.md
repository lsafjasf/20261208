# difcheck — 题目群体差异（DIF）分析工具

仅使用 Go 1.24 标准库（`encoding/json`、`math`、`math/rand` 等），无第三方依赖。

## 业务规则与实现映射

- **本地 mock 分组样本**：`internal/mockgen` 按确定性种子生成 2×2 群体（语言 zh/en × 课程 v2024/v2018），其中一个群体刻意只有 24 人。
- **门槛、教师说明、题目版本分别存 JSON**：`data/thresholds.json`、`data/teacher_notes.json`、`data/items.json` 三个文件职责独立；mock 样本与分析结果写入 `output/`。
- **语言差异不等于能力差异**：归因器只依据群体元数据给出 `possible_translation_version_difference` / `possible_curriculum_version_difference` / `mixed_...` 等假设，不下能力结论。
- **门槛满足后仍需教师说明**：统计上可疑的当前版本状态为 `suspicious_pending_teacher_note`，只有在 `teacher_notes.json` 中存在对应版本说明后才转为 `reviewed_with_teacher_note`。
- **保留原题与修订题结果**：`revise` 只追加新版本、不改写旧样本；报告的 `version_history` 同时保留两个版本的每次运行记录，旧版本标记为 `superseded_version_kept_for_history`。
- **小样本不归咎题目**：任一组样本低于 `min_group_sample` 时，该组比较直接标记 `sample_below_threshold`，不参与显著判定（题目 I4 演示该场景）。
- **答题分布、语言、课程版本一并比较**：同时输出每组答题分布；正确率用两比例 z 检验，选项分布用卡方同质性检验（基于 `math.Lgamma` 实现正则化伽马函数）。I5 演示“正确率无差异但选项分布异常”。
- **修改题目后旧统计重新评估**：再次 `analyze` 时旧版本统计基于原始样本重新计算，新运行追加到历史，旧结果不删除。

## 目录

- `cmd/difcheck`：CLI 入口（generate / analyze / revise / note）
- `internal/model`：JSON 数据模型
- `internal/mockgen`：本地 mock 样本生成
- `internal/stats`：z 检验、卡方检验（纯标准库）
- `internal/analyze`：门槛校验、群体比较、归因、状态机与历史合并
- `internal/storage`：JSON 读写
- `data/`：门槛、题目版本、教师说明
- `output/`：mock 样本 `responses.json` 与分析报告 `report.json`

## 使用

```bash
go run ./cmd/difcheck generate
go run ./cmd/difcheck analyze

go run ./cmd/difcheck note --item I2 --version v1 \
  --teacher 李老师 --conclusion curriculum_bias --note "差异来自课程版本"

go run ./cmd/difcheck revise --item I1 --version v2 \
  --reason "修订英文选项表述" --text-en "How many lines of symmetry ..."

go run ./cmd/difcheck analyze   # 旧版本重新评估，历史结果保留
go test ./...
```

## 判定口径

- 组间比较以中文-新课程群体为参照组。
- 正确率差异需同时满足 `p < alpha` 与效应量（正确率差绝对值）`>= min_effect_size` 才标记。
- 卡方检验在任一期望频数低于 5 时标记 `chi2_unreliable`，不单独作为可疑依据。
- 所有阈值集中在 `data/thresholds.json`，调整后重新运行 `analyze` 即按新口径重新评估。
