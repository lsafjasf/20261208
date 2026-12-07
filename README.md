# driftctl

分组指标重算与分布偏移标注工具。仅依赖 Go 1.24 标准库。

## 规则

- 来源、标签与抽样权重先对照（`weights.json` 声明合法来源/标签与加权规则），对照失败拒绝入库。
- 批次撤回后只重算受影响分组，分母由当前活跃样本重新汇总，旧分母不沿用。
- 标签修订与样本删除不能同批静默生效；同一分组的指标按批次依次重算，每个版本保留各自触发批次。
- 人群分布偏移用 PSI 标出偏移区间；区间内之前的旧指标标记为不可比。
- 加权规则与每次触发批次均以 JSON 文件保管（`examples/`）。

## 用法

```sh
go build ./cmd/driftctl

# 本地 mock：可调配人群比例以检验分组
./driftctl mock   -conf examples/mock-baseline.json -out s1.json
# 入库（先做来源/标签/权重对照）
./driftctl ingest -store store.json -weights examples/weights.json -samples s1.json
# 应用触发批次（withdraw / label_revision / deletion，单批次单类型）
./driftctl apply  -store store.json -weights examples/weights.json -batch examples/batches/relabel-b3.json
# 报告：基线/当前分布、PSI 偏移区间、各分组指标版本与可比性
./driftctl report -store store.json
```

## 测试

```sh
go test ./...
```
