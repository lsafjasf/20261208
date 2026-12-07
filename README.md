# 20261208

## 文献对照矩阵与冲突保留工具（litcompare）

纯 Go 1.24 标准库实现，无外部依赖。流程：

1. **样例抽取**：从 `testdata/papers/*.json` 读取每篇论文的来源片段、实验证据与样本条件。
2. **本地 mock 比对**：客户端把原始对象/方法维度 POST 给本地 HTTP mock（`/compare`），
   mock 依据 `testdata/synonyms.json` 同义词分组返回规范维度；客户端带 context、超时与退避重试。
3. **对照矩阵**：按规范研究对象归并同义维度（对象、方法、样本、结论四要素），
   方法作为单元内对照维度保留——即使各文献方法不同、写法不同，相反结论仍落在同一单元，不会被抹平。
4. **冲突保留**：单元内结论方向不一致即标记 `conflict`，原样保留各文献结论与样本条件，
   综述只展示分歧，**不取均值、不合成一致答案**；同方向标 `consistent`，单条目标 `single`。
5. **按论文分别落盘**：来源片段与命中的冲突单元写入 `output/papers/<paper_id>.json`，
   完整矩阵写入 `output/matrix.json`，分歧综述写入 `output/review.md`。

### 运行

```bash
# 进程内自动启动 mock，跑完整流程
go run . run

# 或先启动外部 mock，再指定地址比对
go run . serve --addr 127.0.0.1:8787
go run . run --mock-addr http://127.0.0.1:8787

# 测试
go test ./...
```

### 目录

- `internal/domain`：论文、证据、样本条件与按论文输出的类型。
- `internal/synonym`：同义词分组与维度规范化。
- `internal/mock`：本地 mock HTTP 服务与比对客户端。
- `internal/matrix`：对照矩阵构建与冲突判定。
- `internal/pipeline`：加载、编排、JSON/综述输出。
- `testdata`：同义词典与 6 篇示例文献（含高血压、2 型糖尿病两组相反结论）。
