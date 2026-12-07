# 题库合并与删题影响检查

Go 1.24 纯标准库实现的小型题库工具，覆盖题库合并、变体保留、删题和旧试卷复查。

## 运行

```bash
go test ./...
go run ./cmd/qbank -out report.json
```

指定要删除的题目 ID：

```bash
go run ./cmd/qbank -delete q-http-404 -out report.json
```

演示数据由 `mock` 包在本地生成，固定随机种子，不访问网络。重复题、答案口径不同的变体、干扰项和试卷引用都在其中。

## 合并规则

- 去重键由题干、答案、知识点三元组共同组成，不会仅因题干相似就合并。
- 三元组完全一致的记录合并为一条，课程、干扰项和来源 ID 取并集。
- 题干相同但答案或知识点不同的记录保留为变体。
- 变体记录包含 `answerDifference` 和 `applicableCourses`；变体签名参与后续合并身份，避免再次被合并回基准题。
- 合并操作幂等：对合并结果再次执行合并，不会丢失已经标记的变体。

## 删题规则

- 删除仅从活动题库移除题目，不修改 `ExamPaper.Questions` 中的历史引用。
- 删除后重新检查关联试卷，`deletionImpact.recheckedPapers` 给出 `needs-revision` 和缺失题目 ID。
- 合并产生的来源 ID 也算题目别名；删除基准题时，引用任一来源 ID 的旧试卷都会进入影响范围。

## JSON 输出

`report.json` 中相关字段分开保存：

- `questionBank`：删除后的活动题库。
- `mergeReport`：合并数量、去重簇和保留的变体。
- `deletionImpact`：删题快照、题库数量变化、受影响试卷和复查结果。
- `oldExamReferences`：原样保留的旧试卷引用及 `preserved` 标记。
- `examPapers`：未被删题操作改写的完整历史试卷。
