# 20261208

## 课程目标覆盖矩阵核对工具（coursecover）

Go 1.24、仅标准库（`go.mod` 声明 `go 1.24`，无第三方依赖）。解决的问题：课程目标换版后，活动与评估仍沿用旧标识/旧版本时，按目标 ID 粗匹配的覆盖矩阵会显示“全部完整”。本工具以 `目标标识@目标版本` 为逐项匹配键，把虚假完整暴露为**缺失、多余、冲突**三类项，并以评估证据作为覆盖闸门。

### 题目要求 → 规则落地

- **目标标识与活动版本逐项匹配**：匹配键为 `OBJ-01@v2` 这样的复合键，strict 模式同时比较 ID 与版本；`matrix -mode id-only` 与 `compare` 保留旧的“仅按 ID”匹配作为对照，专门复现虚假完整。
- **列出缺失 / 多余 / 冲突**（`cover.go`）：
  - `missing`：当前目标没有严格匹配且带证据的覆盖，原因细分为 `no-exact-activity`（含 `version-mismatch`、`no-reference`）与 `evidence-required`。
  - `extra`：活动引用的目标 ID 在当前注册表不存在（删除或重编号），如 `ACT-06 → OBJ-06@v1`。
  - `conflict`：同一目标 ID 但活动引用版本陈旧，如 `ACT-02 → OBJ-02@v1` 对当前 `OBJ-02@v2`；同一 ID 并存多版本时标记 `split` 与 `other_versions`。
- **无证据的覆盖不可自动通过**：活动即使键完全匹配，只要关联评估没有任何非空 `evidence`，矩阵行即为 `needs-evidence`，`verify` 阻断；mock 候选自带的“证据模板”只是建议，不等于真实评估证据。
- **多目标共同引用的联动检查**：`impact -activity ACT-07` 枚举该活动的全部引用（`OBJ-04@v2` 精确、`OBJ-05@v1` 冲突）、共享评估 `ASM-07` 与证据条数；`-from/-to` 输出改指前后状态预览，并在 `cross_check` 中显式要求复核其他共同目标与共享证据。预览不写库；`revise retarget` 才落盘并追加修订依据。
- **教师豁免但不抹掉缺口**：`exempt add` 写入 `data/exemptions.json`（教师、理由、依据、可选版本/问题类型/过期时间）。报告里原始 `missing`/`conflict` 一项不少，只在生效状态与门禁上叠加 `exempted` 或豁免确认标记；过期豁免自动失效。
- **本地 mock 产出活动候选**：`mock candidates` 用确定性内置目录为仍缺“严格匹配活动”的目标生成 `CAND-<目标>-<序号>`（无网络、无随机、可重复），写入 `data/activity-candidates.json`；`revise adopt` 把候选采纳为正式 `ACT-..`。
- **豁免与修订依据进入 JSON**：教师豁免在 `data/exemptions.json`；课程修订依据（换版映射、过渡安排、retarget/retire/adopt 记录）在 `data/revisions.json`；矩阵、对比、影响分析产物写入 `artifacts/`。

### 种子场景（`data/`）

课程 `CS-2026 数据结构与算法`，5 个当前目标均为 `v2`（修订依据 `REV-2026-01` 记录了 `OBJ-01~04` 升版与 `OBJ-06 → OBJ-05` 的重编号合并）。7 个活动、7 份评估刻意保留换版前的旧标识：

- `OBJ-01@v2` ← `ACT-01@v2` + `ASM-01` 证据齐全 → 真实覆盖。
- `OBJ-02@v2` ← 仅 `ACT-02` 引用 `OBJ-02@v1`（有证据）→ 冲突+缺口，已有教师豁免 `EXM-001`（依据 `REV-2026-02` 过渡安排）。
- `OBJ-03@v2` ← `ACT-04@v2` 精确匹配但 `ASM-04` 证据为空；同时 `ACT-03` 仍引用 `OBJ-03@v1` 形成版本并存。
- `OBJ-04@v2` ← `ACT-05` 与共用活动 `ACT-07` 均精确匹配且有证据 → 真实覆盖。
- `OBJ-05@v2` ← 共用活动 `ACT-07` 只带草稿引用 `OBJ-05@v1`；旧 `ACT-06` 引用已删除的 `OBJ-06@v1`（多余项）。

初始严格报告：真实覆盖 2、缺证据 1、缺口 2、豁免生效 1；`missing=3 extra=1 conflicts=3`，`verify` 退出码 1（5 个阻断项）。对照之下，旧的 id-only 矩阵显示 **5/5 全部覆盖**，`compare` 判定 `OBJ-02/OBJ-03/OBJ-05` 为 3 个虚假完整目标（`OBJ-03` 的旧活动证据还会被错误地挪用到新版本目标上）。

### 快速开始

```sh
go test ./...            # 13 个单元/端到端测试
bash scripts/demo.sh     # 一键复现完整场景并生成 artifacts/
make race               # race 检测器跑全部测试

go run ./cmd/coursecover matrix  -dir data -out artifacts/coverage-matrix.json
go run ./cmd/coursecover compare -dir data -out artifacts/comparison.json
go run ./cmd/coursecover impact  -dir data -activity ACT-07 -from OBJ-05@v1 -to OBJ-05@v2 -out artifacts/impact-act07.json
go run ./cmd/coursecover mock    candidates -dir data
go run ./cmd/coursecover verify   -dir data   # 种子数据预期退出 1
```

### 命令一览

| 命令 | 作用 |
| --- | --- |
| `matrix -dir D [-mode strict\|id-only] [-out F]` | 输出覆盖矩阵与缺失/多余/冲突清单；带 `-out` 写 JSON 并打印文本报告，否则向 stdout 输出 JSON。 |
| `issues -dir D [-json]` | 只列三类差异与门禁结论。 |
| `compare -dir D [-out F]` | 并排对比 id-only 与 strict 两种匹配，逐行标注 `false_complete`。 |
| `impact -dir D -activity ACT [-from K] [-to K] [-out F]` | 共享活动的多目标扇出、共享证据复核与改指预览（只读）。 |
| `mock candidates -dir D [-out F]` | 本地确定性 mock 生成活动候选并落盘 `activity-candidates.json`。 |
| `exempt add -dir D -objective OBJ-xx -teacher T -reason R [-version vN] [-issue-kind K] [-basis REV-xx] [-expires YYYY-MM-DD]` | 追加教师豁免到 `exemptions.json`。 |
| `revise retarget -dir D -activity ACT -from K -to K -basis 依据 [-teacher T]` | 修正活动引用键并追加 `revisions.json` 修订依据。 |
| `revise retire -dir D -activity ACT -basis 依据 [-teacher T]` | 将活动标记 `retired`（移出活跃差异、保留审计记录）并登记修订依据。 |
| `revise adopt -dir D -candidate CAND-.. -basis 依据 [-teacher T]` | 采纳 mock 候选为新活动 `ACT-..` 并登记修订依据。 |
| `verify -dir D [-out F]` | 门禁：全部目标“证据覆盖或有效豁免”且无未处理多余/冲突时退出 0，否则退出 1。 |

### 修复闭环（demo 已在临时副本验证）

`scripts/demo.sh` 在 `mktemp` 副本上执行，不改动 `data/` 种子：

1. `exempt add OBJ-03`：教师登记证据补录与旧实验停开，豁免生效但 `OBJ-03` 的缺证据缺口与 `ACT-03` 冲突仍在报告中。
2. `revise retarget ACT-07 OBJ-05@v1 → OBJ-05@v2`：共享活动一处换版；`impact` 已先行确认另一共同目标 `OBJ-04@v2` 与 `ASM-07` 证据不受影响，换版后 `OBJ-05` 凭共享证据转为真实覆盖。
3. `revise retire ACT-06`：失效的 `OBJ-06@v1` 多余引用随活动退役移出活跃清单，退役依据留在 `revisions.json`。
4. `verify` 退出 0；`artifacts/coverage-matrix-remediated.json` 仍显示 `missing=2 conflicts=2`（均带豁免确认）与 `retired_activities=["ACT-06"]`——**豁免与修订让门禁可放行，但没有抹掉任何原始缺口**。

### 目录结构

- `cmd/coursecover/main.go`：CLI 入口，调用 `coursecover.Run`。
- `model.go`：`Key`（`ID@Version`）、目标/活动/评估/证据/豁免/修订/候选模型与数据集查询。
- `cover.go`：strict/id-only 匹配、矩阵构建、缺失/多余/冲突分类、证据闸门、豁免叠加、门禁汇总。
- `impact.go`：共享活动影响扇出、改指预览、两种匹配器对比。
- `mock.go`：确定性本地候选目录与生成规则。
- `store.go`：JSON 文件装载/保存，豁免与修订追加，引用改指、活动退役、候选采纳。
- `render.go`：矩阵、清单、对比、影响分析的中文文本渲染。
- `cli.go` / `cli_mutate.go`：参数解析与全部子命令。
- `*_test.go`：13 个测试，覆盖种子三分类、虚假完整对照、证据闸门、豁免不删缺口、过期豁免、共享扇出、mock 确定性、JSON 往返与 CLI 修复闭环退出码。
- `data/`：`objectives.json`、`activities.json`、`assessments.json`、`exemptions.json`、`revisions.json`、`activity-candidates.json`。
- `artifacts/`：演示生成的矩阵（strict / id-only / 修复后）、对比、影响分析与门禁文本。
- `scripts/demo.sh`、`Makefile`：一键演示与 `fmt/vet/test/race/build/demo`。

### 验证

```sh
gofmt -l . && go vet ./...
go test -race -count=1 ./...
make demo
```

实现仅使用 Go 1.24 标准库（`encoding/json`、`os`、`path/filepath`、`sort`、`strings`、`strconv`、`regexp`、`time`、`fmt`、`io`、`bytes` 等），参数解析为自研的轻量 flag 风格，不依赖任何第三方模块；`go.mod` 声明 `go 1.24`。
