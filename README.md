# 实验复现账本

纯 Go 1.24 标准库实现的模拟实验清单、逐项比较与复现判定工具。仓库不依赖第三方模块，随机种子、环境指纹、指标、异常和产物哈希都会写入 JSON 证据文件。

## 核心约束

- 边界数值通过 manifest 中的 `mock.boundaries` 注入本地 mock。
- 指标使用严格相等比较；仅“接近”的数值仍判为不同，不能作为复现依据。
- 比较结果会明确给出种子/环境/参数归因；种子或环境不一致时不会直接归因参数。
- 每次尝试写入唯一目录；失败运行写入独立 `failure.json`，不会改动已有 `success.json`。
- 环境必须同时包含 `dependencies` 和 `external_inputs`；缺任一项时复现结论为 `partial_reproduction`。
- 复现结论要求指标、异常、产物哈希全部精确一致，且种子、参数和环境指纹一致。

## 快速开始

```bash
go test ./...
go run ./cmd/experimentctl run \
  -manifest examples/suite.json \
  -out .evidence/a
```

再运行一次同清单到另一个证据目录，比较两次成功证据：

```bash
go run ./cmd/experimentctl run \
  -manifest examples/suite.json \
  -out .evidence/b

go run ./cmd/experimentctl compare \
  -baseline .evidence/a/runs/boundary-probe/success.json \
  -candidate .evidence/b/runs/boundary-probe/success.json \
  -out comparison.json

go run ./cmd/experimentctl reproduce \
  -baseline .evidence/a/runs/boundary-probe/success.json \
  -candidate .evidence/b/runs/boundary-probe/success.json \
  -out conclusion.json \
  -strict
```

若要观察随机种子的影响，运行 `examples/suite-seed-change.json` 后再执行相同比较：

```bash
go run ./cmd/experimentctl run \
  -manifest examples/suite-seed-change.json \
  -out .evidence/seed-change
```

`comparison.json` 会将 `attribution` 标为 `seed_or_environment`，复现结论为 `not_reproduced`。

边界场景：

```bash
go run ./cmd/experimentctl run -manifest examples/suite-partial.json -out .evidence/partial
# environment_complete=false；再次运行后 reproduce，结论为 partial_reproduction

go run ./cmd/experimentctl run -manifest examples/suite-failure.json -out .evidence/failure
# 失败依据写入 runs/diverge/<run-id>/failure.json
```

## 证据目录

`run` 命令生成：

```text
evidence/
  environment.json                    # 环境描述、缺失项、SHA-256 指纹
  manifest.json                       # 完整实验清单及本次全部运行记录
  runs/<experiment>/success.json      # 最近一次成功证据
  runs/<experiment>/<run-id>/run.json # 不可变运行记录
  runs/<experiment>/<run-id>/failure.json
                                      # 失败运行依据（仅失败时生成）
```

`compare` 默认写入 `comparison.json`，`reproduce` 默认写入 `conclusion.json`；传 `-out -` 时输出到标准输出。

## Manifest

```json
{
  "schema_version": "1.0",
  "suite": "boundary-replay",
  "environment": {
    "dependencies": {"sim-core": "1.4.2"},
    "external_inputs": {"dataset.csv": "sha256:8f..."}
  },
  "experiments": [
    {
      "id": "boundary-probe",
      "seed": 42,
      "parameters": {"scale": 1.0},
      "mock": {
        "boundaries": {"lower": 0.0, "upper": 100.0}
      }
    }
  ]
}
```

`mock.metrics`、`mock.exceptions`、`mock.artifacts` 可用于注入固定 mock 结果；`mock.fail`、`mock.failure_code` 和 `mock.failure_cause` 用于构造失败运行。未注入指标时，mock 会生成输入汇总、边界值指标和由种子及环境指纹驱动的采样值。

## Go API

```go
store, _ := experimentledger.NewStore(".evidence")
evidence, _ := experimentledger.RunManifest(manifest, store, experimentledger.MockRunner{})
comparison := experimentledger.CompareRuns(baseline, candidate)
conclusion := experimentledger.Reproduce(baseline, candidate)
```

`CompareRuns` 返回 `metrics`、`exceptions`、`artifacts` 三组逐项差异，以及 `same_seed`、`same_environment`、`same_parameters` 和 `attribution`。`Reproduce` 返回 `reproduced`、`partial_reproduction` 或 `not_reproduced`，并在失败时写入 `failure_basis`。
