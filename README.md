# defectreview — 图像瑕疵复查与再训练闸门

Go 1.24 纯标准库实现。人工复查只追加独立记录，始终绑定操作者、原图版本与原图
像素坐标；训练导出只读取已确认标签；冲突进入单独的裁定队列；模型升级只改动
未确认项。边界图片由本地 mock 生成并进入复查，全部审计信息落 JSON。

## 需求与实现对应

| 需求要点 | 实现位置与行为 |
| --- | --- |
| 人工复查绑定操作者和原图版本 | `Image` 保存 `id/version/sha256`；`RecordReview` 复制候选绑定的原始版本与 SHA，并校验它仍是当前版本。版本被替换后旧候选返回 `ErrStaleImageVersion`。复核记录写入 `reviews.json` 的 `operator_id/image_version/image_sha256/original_box` |
| 再训练只能读取已确认标签 | `Store.TrainingSet` 只导出当前原图版本、无待裁定冲突、且最新记录为 `confirmed` 的标签；未复审候选、冲突记录和过期版本全部排除。结果写入 `training-labels.json` |
| 冲突样本单列待裁定 | 同一候选出现标签或处置不一致的确认记录时，相关记录转为 `conflict`，并写入独立的 `conflicts.json`，状态为 `pending_adjudication`。裁定人生成 `label_source=adjudication` 的新确认记录后，冲突转为 `resolved`，训练只读取裁定标签 |
| 边界图片借本地 mock 进入复查 | `BuildMock` 用 `image/png` 生成 4 张原图；`IMG-EDGE-01` 的 8×8 瑕疵位于 `(0,232)` 图像边界，候选来源为 `local-mock:boundary`，默认规则下直接进入队列 |
| 来源、操作者、坐标保持绑定 | `Review` 与 `TrainingLabel` 都同时携带 `label_source`、`operator_id`、`image_id/version/sha256` 和 `original_box`；`zoom` 只作为补充证据，坐标始终是原图坐标 |
| 相似瑕疵不必然同优先级 | 队列不按外观类别聚类；优先级由类别权重、置信度、批次权重、强制复查和人工整图判定共同决定。人工已判废的图片默认增加 `manual_scrap_boost=2.5`。demo 中同类同置信度的两个候选优先级为 `2.84` 与 `0.34` |
| 类别、置信度、批次规则生成待审队列 | `rules.json` 定义类别阈值/权重、批次阈值/权重/强制复查、最大队列长度；`queue.json` 保存排序结果、优先级、命中原因和规则 SHA-256 |
| Go 1.24 标准库放大区域复查 | `ZoomRegion` 使用 `image`、`image/png`、`image/jpeg`、`image/draw` 裁切并按最近邻放大；不引入第三方图像库。`MapZoomPoint` 把放大图像像素映射回原图坐标 |
| 升级模型只重判未确认项 | `UpgradeModel` 跳过已确认候选、待裁定冲突和过期版本，只替换未确认候选的类别/置信度/模型版本，并保留旧预测历史。结果写入 `upgrade-report.json`，同时重建队列 |

## 目录结构

```
go.mod                          module defectreview（go 1.24）
review/
  types.go                      原图、候选、复核、冲突、规则、队列与训练类型
  store.go                      JSON 原子写、flock 跨进程锁、领域查询
  service.go                    原图版本登记、候选注入、复核、冲突、裁定
  rules.go                      规则匹配、队列排序、训练导出、模型升级
  report.go                     queue/training/upgrade 的命令服务封装
  mock.go                       本地 PNG 生成、边界图和相似瑕疵对
  zoom.go                       原图区域裁切、最近邻放大、坐标映射
  demo.go                       端到端不变量演示
  *_test.go                     版本、冲突、优先级、升级、zoom 测试
cmd/defectreview/main.go        CLI 入口
cmd/defectreview/commands.go    CLI 子命令
scripts/demo.sh                 vet + test + demo 一键脚本
```

## 存储布局（`<dir>/`）

```
images.json               原图版本档案：ID、version、SHA-256、尺寸、批次、人工整图判定
candidates.json           模型候选：类别、置信度、原图坐标、模型版本、预测历史
reviews.json              人工复查：来源、操作者、原图版本/SHA、原图坐标、zoom 证据、状态
conflicts.json            冲突样本单列：双方标签/处置、待裁定或已裁定、裁定复核 ID
rules.json                类别与批次规则、人工判废/强制复查加权、队列上限
queue.json                当前待审队列快照、规则摘要、排序原因
training-labels.json      训练导出：仅当前版本、无冲突的已确认标签
upgrade-report.json       模型升级逐候选动作：rejudged / skipped 及原因
review.lock               flock 跨进程互斥锁
mock/*.png                本地生成的原始图片
zooms/*.png               放大复查输出，坐标映射仍写回复核记录
```

## 快速开始

```bash
# 本机验证工具链为 go1.24.4 linux/amd64
go test ./... -count=1
go test -race ./review -count=1
go vet ./...
gofmt -l .                    # 应无输出

# 一键演示：mock -> 冲突 -> 裁定 -> 边界复查 -> 优先级 -> zoom -> 模型升级
bash scripts/demo.sh
```

`demo` 连续打印 13 行 `[PASS]`，并把完整数据留在 `demo-data/`，可直接检查
`reviews.json`、`conflicts.json`、`queue.json`、`training-labels.json` 和
`upgrade-report.json`。

## 分步命令

```bash
go run ./cmd/defectreview mock -dir ./data
go run ./cmd/defectreview queue -dir ./data

# 人工确认：box 默认为候选框；显式填写时必须是原图像素坐标
go run ./cmd/defectreview review -dir ./data \
  -candidate CD-EDGE-01 -label burr -by op-edge \
  -source boundary-mock -disposition rework \
  -box 0,232,8,8 -zoom 0,232,8,8 -zoom-scale 8

# 第二次不同结论会生成冲突，不进入训练导出
go run ./cmd/defectreview review -dir ./data \
  -candidate CD-WELD-01 -label stain -by op-wang -box 80,90,160,24
go run ./cmd/defectreview conflicts -dir ./data
go run ./cmd/defectreview adjudicate -dir ./data \
  -conflict CF-... -label scratch -by op-qa -disposition scrap

# 只读取已确认标签
go run ./cmd/defectreview export -dir ./data

# 只重判未确认项，已确认/待裁定/过期版本保持不动
go run ./cmd/defectreview upgrade -dir ./data -model mock-model-v2

# 放大某一原图区域，输出 PNG 与原图坐标
go run ./cmd/defectreview zoom -dir ./data \
  -image IMG-EDGE-01 -box 0,232,8,8 -scale 8
```

## 关键设计说明

- **原图不可隐式替换**：新版本必须大于当前版本；候选固定记录版本与内容哈希。
  复核、裁定、训练导出都再次对齐当前版本，旧坐标不会悄悄套到新原图。
- **冲突不改写原始标注**：冲突双方记录保留为 `conflict`，裁定另追加一条
  `adjudication` 确认记录。训练导出只取最新确认记录，因此不会把两方标签混入训练集。
- **队列是规则重算而非人工排序**：类别阈值、批次阈值、强制复查和整图判废分别
  参与优先级；排序结果保存 `reasons`，便于解释“为什么这两个相似瑕疵不同等级”。
- **判废只影响优先级，不伪造标签**：整图 `manual_verdict=scrap` 绑定操作者和
  版本；它提高同图其它待审候选的优先级，但不会把未确认候选写成训练标签。
- **升级隔离确认数据**：模型升级只改候选预测字段，不动复核记录；因此
  `training-labels.json` 在升级前后应完全一致。
- **持久化**：每个 JSON 先写同目录临时文件、`fsync`、`rename`，再同步目录；
  `review.lock` 使用 `syscall.Flock` 串行化跨进程写事务。

## 验证结果（go1.24.4 linux/amd64）

- `gofmt -l .` 无输出；`go vet ./...` 通过。
- `go test ./... -count=1`：`review` 包全部测试通过。
- `go test -race ./review -count=1` 通过。
- `go run ./cmd/defectreview demo -dir ./demo-data`：13 项不变量全部 `[PASS]`。
- demo 最终统计：`queue=5 training_labels=3 rejudged=5 skipped=3`。
