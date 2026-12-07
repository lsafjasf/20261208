# coursealt — 课件图像替代文本管理（Go 1.24 标准库）

课件图片换版后，如果替代文本仍在描述旧图，读屏用户会得到错误信息。
本项目用 Go 1.24 纯标准库（`encoding/json`、`text/tabwriter`、`crypto/sha256`、
`os`、`sync` 等，无第三方依赖）实现替代文本的编辑、审计与预览，
让“替代文本与当前图像版本一致”成为可校验、可留痕的闭环。

## 需求与实现对应

- **图表和公式截图由本地 mock 切入课件**：`courseware/mock.go` 的
  `MockSource` 在内存中维护页面与图像区域，`MutateImage` 模拟换图；
  `Source` 接口与真实 CMS 同形，无需外部服务即可复现全流程。
- **语言、坐标与可访问性状态在 JSON 中成组保存**：`alttext/store.go` 把
  每个“页面 × 区域 × 语言”落为一个 `RegionGroup`，分组内同时携带
  `language`、`box` 坐标与 `status`，文件为 `alttext.json`。
- **页面版本与图像区域共同定位**：`courseware/types.go` 中区域由
  `PageID + RegionID` 定位，换图时区域 ID 与 `Box` 不变，只更新
  内容哈希 `Revision` 并递增页面 `Version`。
- **换图后旧描述显式标 stale**：`alttext/audit.go` 比对记录里的
  `pageVersion/imageRevision/box` 与当前快照，任一不匹配即标记
  `stale`，预览中追加“描述旧图，待更新”，不会再被当成正确描述。
- **编辑和预览描述**：`alttext/editor.go` 负责校验后写入；
  `alttext/preview.go` 以纯文本表格输出读屏视角，缺项与 stale 显式可见。
- **装饰图不生成冗长说明**：装饰图只接受空替代文本，任何非空 alt 在
  编辑（`ErrDecorativeVerbose`）与审计两条路径都会被拦下。
- **替代文本与可见图表信息一致**：`alttext/checks.go` 校验图表类型、
  标题、单位、系列与关键结论都在 alt 中出现；英文等语言通过别名表匹配。
- **公式截图补口头描述**：公式必须同时提供 `alt` 与 `spoken`（读法），
  缺口头描述返回 `ErrFormulaNeedsSpoken`，预览单独缩进展示读法。
- **编辑后记录语言和页面版本，避免跨页面复用**：每次写入选入追加式
  `edit-ledger.json`，含语言、页面版本、图像修订号；同一段 alt 出现在
  其他页面时直接 `ErrCrossPageReuse`，审计也会全局扫描复用项。

## 目录结构

```
courseware/
  types.go       课件、页面、图像区域、坐标、图表事实、公式信息、可访问性状态
  mock.go        本地 MockSource：截图切入、换图、确定性修订号与页面版本递增
alttext/
  types.go       替代文本记录、分组、台账、审计报告等领域类型
  checks.go      图表一致性、装饰图冗长、公式口头描述、跨页复用等规则
  store.go       JSON 分组持久化、追加式台账、原子写与目录 fsync
  editor.go      编辑管线：校验 → 成组保存 → 台账留痕
  audit.go       全量审计、stale 识别、状态刷新并落审计报告
  preview.go     屏幕阅读器视角的纯文本预览
cmd/altctl/      命令行入口（demo/audit/edit/decorate/preview/ledger）
```

存储布局：

```
<store>/
  alttext.json                 语言 + 坐标 + 状态成组的替代文本
  edit-ledger.json             追加式编辑台账（语言与页面版本留痕）
  audits/audit-<时间>.json      每次全量审计的发现清单
```

## 快速开始

```bash
go test ./...                                   # 全部单元测试
go run ./cmd/altctl demo -store ./altdata-demo  # 端到端演示完整闭环
```

`demo` 覆盖：初始缺项审计 → 写入图表/公式/装饰图描述 → 拒绝冗长装饰说明
与跨页面复用 → 换图后审计出 stale → 按新图重写 → 复核与预览。

分步命令：

```bash
go run ./cmd/altctl audit -store ./altdata
go run ./cmd/altctl edit -store ./altdata \
  -page p-01 -region r-bar -lang zh-CN \
  -alt "柱状图：2026 Q4 产品线销售额，单位万元，耳机 960 万元最高"
go run ./cmd/altctl edit -store ./altdata \
  -page p-01 -region r-formula -lang zh-CN \
  -alt "环比增长率公式截图" \
  -spoken "g 等于 V t 减 V t 减 1 的差除以 V t 减 1，再乘百分之百"
go run ./cmd/altctl decorate -store ./altdata -page p-02 -region r-ornament -lang zh-CN
go run ./cmd/altctl preview -store ./altdata
go run ./cmd/altctl ledger  -store ./altdata
```

## 可访问性状态

| 状态 | 含义 |
| --- | --- |
| `ok` | 替代文本存在且与当前图像版本匹配 |
| `missing` | 缺少替代文本（或公式/插图 alt 为空） |
| `stale` | 图像已换版或坐标变化，描述仍指向旧图 |
| `decorative_verbose` | 装饰图携带了冗长说明 |
| `formula_no_spoken` | 公式截图缺少口头读法描述 |
| `chart_mismatch` | 图表 alt 未覆盖可见图表信息 |
| `reused` | 替代文本跨页面复用 |
