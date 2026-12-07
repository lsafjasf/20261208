# 20261208

课堂录音整理流程原型，仅使用 Go 1.24 标准库，自动转写/摘要全部由本地 mock 提供。

## 流程与安全约束

1. **重叠发言先行安排**：候选时间段用 `TimeRange.Overlap/OverlapOf` 显式声明，
   mock 转写在对应发言段打 `overlap` 标记；未声明的意外重叠会被校验拒绝。
2. **锁定时间坐标**：候选时间段经标准库 `time.Duration` 核对（非负、起早于止、
   不超音频总长、重叠须声明）后锁定，写入工程 JSON 的 `timeline`。
3. **自动摘要不可直接信任**：所有摘要段落默认 `pending_manual_review`；
   概念切换、提问起点（含提问的上一句相邻语句）额外标注，等待人工确认。
4. **人工调整起止点**：`timeline.AdjustSegment` 调整发言边界并同步锁定坐标，
   新旧边界写入 `transcript.adjustments` 留痕。
5. **重转写只替换受影响段**：只对与目标区间相交的锁定段调用 mock 重转写，
   未受影响段文本与版本号不动。
6. **边界变化退回人工**：候选段边界与锁定坐标不一致时整段拦截，
   不自动套用、不覆盖锁定文本；对应摘要段落标记 `needs_manual_choice`，
   禁止整段自动替换，只能由 `summary.Resolve` 人工处理。
7. **旧摘要版本落盘**：重新生成前当前版本先归档到 `summary.history`，
   与锁定时间坐标一起保存在同一个 JSON 工程文件中（原子写入）。

## 目录

- `internal/domain`：工程、时间轴、发言段、摘要版本的数据模型
- `internal/timeline`：候选段核对、坐标锁定、人工调整
- `internal/mockas`：本地 mock 转写器与摘要器（无网络）
- `internal/retranscribe`：受影响段重转写与边界拦截
- `internal/summary`：摘要重新生成、逐段比对、人工处理
- `internal/store`：JSON 工程文件的原子读写
- `cmd/demo`：端到端演示

## 运行

```bash
go test ./...
go run ./cmd/demo -scenario boundary_shift   # 模拟相邻发言边界变化，触发人工退回
go run ./cmd/demo -scenario text_only        # 仅文本更新，受影响段正常替换
```

产物写入 `data/project.json`。
