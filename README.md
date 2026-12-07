# 20261208

## 访谈转写证据链（Go 1.24 标准库）

用 Go 1.24 标准库实现的访谈片段证据链系统。每个片段以「主题 + 人物 + 时间」
作为证据链锚点，机器转写置信度与人工确认摘录/观点按片段分别存放在独立
JSON 文件中，任何一方都不能静默覆盖另一方。

### 核心规则

- **本地 mock 制造口述重复**：`internal/transcribe` 用 token 序列模拟口述，
  连续重复词折叠、`<听不清>` 标记降置信度（每次重复 -0.08，每个听不清 -0.15）。
- **重新转写只替换受影响上下文**：文本未变化的片段跳过、不重写文件；变化结果
  只写入 `pending`，旧的 active 证据保留，人工 `Approve` 后才晋升。
- **低置信度人工摘录锁定**：active 置信度低于阈值（默认 0.85）时确认的摘录
  自动 `locked`；重算后原文变化会在 `notices/` 下生成独立变化提示 JSON，
  锁定摘录不可被覆盖或采纳替换。
- **未复核新片段不能替换旧证据**：重转写中出现的新片段以 `pending` 状态保存，
  不进入一致性证据集合。
- **摘要不整份重跑覆盖**：`internal/report` 生成的摘要始终同时保留 active 机器
  文本与人工摘录（含锁定标记）；一致性报告按证据链分组输出一致组与冲突组。

### 目录结构

```
cmd/demo            端到端演示入口
internal/domain     片段、证据链、人工摘录、变化提示等领域模型
internal/transcribe 本地 mock 转写引擎（口述重复/听不清/置信度）
internal/store      按片段分文件的 JSON 存储（原子写入）
internal/pipeline   收录、重转写、锁定、复核采纳/拒绝等业务规则
internal/report     访谈摘要与一致性/冲突报告
internal/fixtures   双模型版本（mock-v1/mock-v2）的演示夹具
internal/clock      可注入时钟，保证时间戳可测试
```

单个片段在磁盘上的布局：

```
interviews/<id>/fragments/<frag>/
  fragment.json   # 锚点、时间轴、状态（不含机器/人工正文）
  machine.json    # active 与 pending 机器转写及置信度
  human.json      # 人工摘录、观点、复核人、锁定标记
  notices/*.json  # 重算导致的原文变化提示
```

### 运行

```bash
go test ./...
go run ./cmd/demo                 # 输出到 artifacts/demo-data
go run ./cmd/demo -data /tmp/x    # 自定义输出目录
```
