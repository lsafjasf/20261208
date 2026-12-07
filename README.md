# reviewloop

本地、零依赖的复习调度器。只用 Go 1.24 标准库，按“掌握度 + 截止时间 + 逾期压力 + 当日容量”生成计划，不把卡片简单按到期时间堆在一天。

## 快速开始

```bash
go run ./cmd/reviewloop seed --dir data --capacity 60
go run ./cmd/reviewloop show --dir data --date 2026-12-08
go run ./cmd/reviewloop list --dir data
go run ./cmd/reviewloop history --dir data
```

`seed` 会创建带锁定和已完成复习的演示数据：

- 一张已完成卡片会以 `frozen=true` 保留在当天计划中；
- 一张条件概率复习被锁定在当天，锁定窗口为 2026-12-08 至 2026-12-09；
- 当天容量 60 分钟，仍放不下的任务顺延并记录超载原因。

构建：

```bash
go build -o reviewloop ./cmd/reviewloop
```

所有命令都接受 `--dir`；默认目录还可通过 `REVIEWLOOP_DATA` 指定。

## 调度规则

1. 当天已完成项先被冻结，计入已消耗容量，重排时不会移动或删除。
2. 人工锁定的复习直接占用其锁定起始日，永远先于普通任务保留。
3. 其余到期任务按优先级分数竞争剩余容量：

```text
score = (1 - mastery) * 100
      + min(逾期天数, 30) * 4
      + 截止时间压力（当天 80，剩余 1 天 50，3 天内 35，7 天内 20）
```

4. 每天只放入装得下的高分任务；放不下的任务自然顺延到后续日期。
5. 完成一次复习后按新掌握度生成下一次到期任务：掌握度越高，间隔越长（1/3/7/14/30 天）。

容量不足时，当天 JSON 会记录可读的 `overload_reasons`。如果确实需要更多时间，可带理由扩容：

```bash
reviewloop relax --dir data --date 2026-12-08 --minutes 40 --reason "面试周临时加练"
```

扩容以 `capacity_extensions` 追加保存，`effective_capacity_minutes` 是基础容量加所有扩容之和。

## 人工锁定与历史

锁定单个复习：

```bash
reviewloop lock --dir data --task <task-id> --start 2026-12-09 --end 2026-12-10 \
  --reason "考试前必须复习"
reviewloop unlock --dir data --task <task-id>
```

锁定复习会优先占用锁定起始日；之后新增课程或卡片并重排时，不会因容量竞争被挤掉。

取消只作用于该次复习，不会删除卡片、其他任务或历史事件：

```bash
reviewloop cancel --dir data --task <task-id> --reason "临时请假"
reviewloop history --dir data --card <card-id>
```

`state.json` 中的 `events` 是追加式历史。完成、取消和 mock 掌握度变化都会留下事件。

## Mock 掌握度波动

单次波动：

```bash
reviewloop mock-mastery --dir data --card card-function --delta -0.12 --date 2026-12-08
```

确定性逐日波动：

```bash
reviewloop mock-wave --dir data --start 2026-12-08 --days 7 --seed 42
```

`mock-wave` 使用标准库 `math/rand/v2` 的 PCG 生成器；同一 seed 与起始掌握度可复现，每天都会写入一条掌握度变化事件。

## JSON 持久化

```text
data/
  state.json
  days/
    2026-12-08.json
    2026-12-09.json
```

`state.json` 保存课程、卡片、任务和追加式复习事件。每天一个文件，避免一次重排覆盖全部历史。每日文件包含：

- `base_capacity_minutes`：当天基础容量；
- `capacity_extensions`：带理由和申请时间的扩容记录；
- `effective_capacity_minutes`：实际可用容量；
- `overload` / `overload_reasons`：超载状态与原因；
- `locks`：当天仍生效的人工锁定窗口及理由；
- `frozen_task_ids`：重排前冻结的已完成任务；
- `items`：已完成或计划中的复习快照，含优先级分数和逾期标记。

写入使用临时文件加原子重命名，避免进程中断留下半截 JSON。

## 常用命令

```bash
reviewloop init --dir data --capacity 60
reviewloop add-course --dir data --id course-math --name "数学"
reviewloop add-card --dir data --course course-math --title "二次函数" \
  --mastery 0.35 --due 2026-12-08 --deadline 2026-12-10 --minutes 20
reviewloop plan --dir data --start 2026-12-08 --days 7
reviewloop show --dir data --date 2026-12-08
reviewloop complete --dir data --task <task-id> --date 2026-12-08 --minutes 20
reviewloop capacity --dir data --date 2026-12-09 --minutes 90
```

`plan`、`show`、`history` 等命令可加 `--json 1` 输出机器可读结果。

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖容量竞争、掌握度/截止时间排序、锁定任务不被新增任务挤掉、已完成项冻结、单次取消保留历史、扩容理由落盘和 mock 掌握度波动。
