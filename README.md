# 20261208

Repository initialized for 20261208.

## planreview — 施工图复核工具

Go 1.24、仅使用标准库。工具围绕“原图 + 独立标注层 + 可审计 JSON”工作，不把模型识别结果当作比例依据。

## 规则

- 先做空间预检：每个图块必须解析到所属图层，`layout` 成功后才进入测量和报告。
- 原图定位：使用 `image/png`、`image/jpeg`、`image/draw` 解码原图，把待核问题映射回像素框，并可裁出复核图。
- 图块移动：图块 revision 递增，旧尺寸引用保留但标记失效；不会删除记录或静默重锚。
- 比例可信：只有图纸中已有的标尺（标题栏/尺寸线）才能确认 mm/pixel。图块自身的 `scale_x/scale_y` 永远不能确认比例。
- 无标尺：只输出归一化相对框和相对中心，JSON 中不出现 `absolute`、`width_mm`、`height_mm`。
- 房间边界：模型识别出的边界属于几何结果，不是比例证据。比例未确认时即使边界存在，也不给出绝对尺寸。
- 人工复核：复核只追加到独立 review 层/文件，原始识别结果始终保留并带 `original_visible: true`。
- 本地 mock：提供墙体、房间、尺寸、图块、模型识别、人工复核六个标注层 PNG。

## JSON 留存

- `drawing.json`：图层、图块、标尺、尺寸引用、房间边界。
- `issues.json`：待核问题及原图像素区域。
- `recognition.json`：模型原始识别结果，人工复核不会改写此文件。
- `scale_basis.json`：比例依据（方法、标尺像素、已知毫米、确认人、证据）。
- `reviews.json`：人工修改结果，同时保存原始区域/边界与修改后区域/边界。

## 命令

```sh
go build -o planreview ./cmd/planreview

./planreview mock    -dir data
./planreview layout  -dir data
./planreview locate  -dir data -issue ISSUE-01 -out crops
./planreview measure -dir data -room ROOM-BED
./planreview scale   -dir data -ruler R-WALL-01 -mm 3000 -by reviewer
./planreview measure -dir data -room ROOM-BED   # 确认后才会出现 absolute
./planreview move    -dir data -block B-DOOR-01 -dx 20 -dy 10
./planreview review  -dir data -recognition REC-LIVING -x 165 -y 625 -w 545 -h 325 -reviewer reviewer-2 -note '复核微调'
./planreview report  -dir data
```

`report` 的顺序固定为：空间关系 → 比例状态 → 房间相对/绝对测量 → 尺寸引用审计 → 原识别与人工复核并列 → 待核问题原图像素定位。

## 测试

```sh
go test ./...
```
