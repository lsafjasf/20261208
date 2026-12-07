# 20261208

Repository initialized for 20261208.

## 自适应练习推荐引擎

`recommender.py` 依据**最新掌握度**（而非旧错题）为学生挑选练习候选：

- 错题历史只说明过去薄弱，不直接决定下一题（`policy.wrong_history_in_scoring=false`），
  尤其课程材料换版后，旧版错题一律按 `revision_basis` 标注过滤。
- 知识点与先修关系（`knowledge.json` 的 `prereqs`）挑选候选；先修未达标时改推先修桥梁题。
- 每个候选标注 Go 1.24 标准库依据（`stdlib_basis`）与换版依据（`revision_basis`，
  每条 `CHG-*` 可回溯到标准库源文件）。
- 学生锁定的计划（`plan.json` `locked=true`）只读，不随模型改变。
- 学生完成练习后用 `feedback` 回写成绩，`mastery.json` / `attempts.json` 中的
  最新掌握度与换版依据随之更新，下一轮推荐立即生效。

### 数据目录

- `mock/`：本地 mock 数据，练习候选先在这里测试。
- `data/`：正式数据（Go 1.24 标准库课程，`REV-GO124-2026-V2` 已换版）。

### 用法

```bash
# 先 mock 测试，再跑正式数据（输出到 artifacts/）
./run_recommend.sh

# 单独运行
python3 recommender.py recommend --data-dir mock --output artifacts/mock-candidates.json
python3 recommender.py recommend --data-dir data --output artifacts/recommendations.json

# 学生完成练习后回写成绩（只更新 mastery/attempts，不动锁定计划）
python3 recommender.py feedback --data-dir data --exercise EX-ROOT-V2-02 --score 0.9

# 回归测试：输出应与 artifacts/ 快照一致
python3 tests/test_recommender.py
```

### 评分模型

`score = 0.45·need + 0.15·readiness + 0.30·plan_priority + 0.10·difficulty_fit`

- `need = (mastery_target − 最新掌握度) / mastery_target`
- `plan_priority = 1 − 0.06·(计划顺序 − 1)`；先修桥梁题取 `bridge_priority = 0.6`
- `difficulty_fit = 1 − 0.5·|题目难度 − (1 + 2·掌握度)|`
- 反馈更新：`掌握度 += feedback_learning_rate · (得分 − 掌握度)`
