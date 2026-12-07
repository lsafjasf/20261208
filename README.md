# 20261208

Repository initialized for 20261208.

## expipe — 实验流程执行器（Go 1.24，仅标准库）

以 JSON 文件（默认 `pipeline.json`）记录资源释放点、执行状态与操作范围的实验流水线工具。

```sh
go build -o expipe .
```

### 命令

- `expipe init -cpu 8 -mem 8192` — 初始化状态文件与资源容量
- `expipe add -id fetch -cmd fetch.sh -cpu 2 -mem 1024 -produces raw -checkpoint` — 添加步骤（`-checkpoint` 设为回退点）
- `expipe set-param <id> <key> <value>` — 修改参数；`cpu`/`memMB`/`output` 会联动重算资源占用与后续依赖，并记录受影响范围
- `expipe validate [-expect-version N]` — 共同校验流程版本（乐观并发）与安全前置条件（容量、前置产物、回退区间占用）
- `expipe move <id> <位置>` — 拖动步骤；依赖/资源冲突会被展示并拒绝，已执行步骤锁定不可被重排覆盖
- `expipe run [-mock-fail <id>]` — 顺序执行；mock 可制造步骤失败，失败后后续占用释放到最近回退点并记录
- `expipe restart [-mock-fail <id>]` — 重启前核对现存资源占用与前置产物，再重置续跑
- `expipe submit` — 幂等提交：内容哈希相同则复用已有提交，不生成并行副本
- `expipe status` — 查看步骤状态、资源释放记录与最近操作范围

### 典型流程

```sh
expipe init -cpu 8 -mem 8192
expipe add -id fetch -cmd fetch.sh -cpu 2 -mem 1024 -produces raw -checkpoint
expipe add -id train -cmd train.sh -cpu 3 -mem 2048 -consumes raw -produces model
expipe validate -expect-version 3
expipe run -mock-fail train   # 制造失败，占用释放到 fetch
expipe restart                # 核对资源与前置产物后续跑
expipe submit && expipe submit # 第二次为重复提交，不生成副本
```
