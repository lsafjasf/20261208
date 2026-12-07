# archiveentity — 历史档案实体候选与可逆合并（Go 1.24，仅标准库）

历史档案里的同名人物、简写地名和跨年代材料，最容易在“看起来很像”时被
自动合并成一条不可逆的错误事实。本工具把合并降级为**显式人工操作**：

1. 每条来源记录先成为独立实体候选，永不按姓名自动合并；
2. 同名记录只生成**成对提示**，来源、上下文、时间逐项展开，提示不落盘为事实；
3. 人工合并必须提交依据和可解析的 `record:` / `source:` 引用；
4. 合并实体可展开每条原名、上下文、时间和来源；
5. `split --restore` 恢复合并前的父实体及其原始时间线；
6. 修订链与访问出处各自由 SHA-256 哈希链保留在同一 JSON 长期档案中。

## 快速开始

```bash
bash scripts/demo.sh        # replay -> candidates -> merge -> show -> restore -> verify -> test
go test ./...               # 单元、集成与 CLI 测试
```

手动分步：

```bash
go run ./cmd/archive --data artifacts/archive.json replay
go run ./cmd/archive --data artifacts/archive.json candidates --kind person --name 李伟
go run ./cmd/archive --data artifacts/archive.json show ent-r-liwei-1912-teacher

go run ./cmd/archive --data artifacts/archive.json merge \
  ent-r-liwei-1912-teacher ent-r-liwei-1913-letter ent-r-liwei-1914-roster \
  --id ent-liwei-early --label "李伟（1912-1915，待考合并）" \
  --basis "同名、同校同职务、时间连续；仍需人工复核" \
  --cite record:r-liwei-1912-teacher \
  --cite record:r-liwei-1913-letter \
  --cite record:r-liwei-1914-roster

go run ./cmd/archive --data artifacts/archive.json show ent-liwei-early

go run ./cmd/archive --data artifacts/archive.json split ent-liwei-early --restore \
  --basis "撤销待考合并，恢复三个独立候选人" \
  --cite record:r-liwei-1912-teacher \
  --cite record:r-liwei-1913-letter \
  --cite record:r-liwei-1914-roster

go run ./cmd/archive --data artifacts/archive.json verify
```

全局参数放在子命令前：

```bash
--data FILE      默认 artifacts/archive.json，也可用 ARCHIVE_DATA
--actor NAME     审计主体；默认 ARCHIVE_ACTOR 或 local-operator
```

## 命令

| 命令 | 作用 |
| --- | --- |
| `init` | 初始化 JSON 档案 |
| `import FILE` | 导入 JSON 夹具；`-` 表示 stdin；同批次幂等 |
| `replay [FILE]` | 重放夹具；默认使用内嵌的 1900-1985 跨年代 mock |
| `records` | 查看不可变来源记录，可按 `--kind`、`--name` 过滤 |
| `entities` | 查看实体节点，默认只显示 active |
| `candidates` | 同名实体成对提示，标注 strong / moderate / gap / likely distinct |
| `show ENTITY` | 展开实体全部原名、上下文、时间、来源、时间线与依据 |
| `merge ...` | 人工合并；必须提供 `--basis` 和覆盖每个输入的 `--cite` |
| `split ENTITY --restore` | 撤销该实体最近一次合并，恢复父实体时间线 |
| `split ENTITY --extract R1,R2` | 把精确记录移入新实体，原实体保留其余记录 |
| `history` | 修订链；可用 `--entity` 过滤 |
| `access` | 访问出处链；记录每次查看、合并、拆分、导出 |
| `verify` | 重算修订链和访问链，输出状态指纹 |
| `export FILE` | 写完整 JSON 快照 |

所有查询命令都支持 `--json`；`show`、`merge`、`split` 还会展开 `members` 和
`timeline`，每条成员都带 `recordId`、原名、上下文、源文件与引用。

夹具格式（`import` / `replay FILE`）：

```json
{
  "batch": {"id": "batch-001", "title": "示例批次"},
  "sources": [{
    "id": "src-1",
    "archive": "某档案馆",
    "citation": "某卷宗，档号 X-001"
  }],
  "records": [{
    "id": "r-1",
    "kind": "person",
    "name": "李伟",
    "sourceId": "src-1",
    "context": "某学堂 教员",
    "time": {"text": "1912年", "startYear": 1912, "endYear": 1912}
  }]
}
```

`kind` 只接受 `person` / `place`；`sourceId` 必须能解析；来源缺 `citation`、
记录缺上下文或时间线索都会在导入事务中拒绝。同一 `batch.id` + 同一文件
SHA-256 重放直接跳过，同一批次 ID 换内容则冲突失败。

## 需求与实现对照

| 要求 | 实现位置 | 可验证证据 |
| --- | --- | --- |
| 同名/简写地名相遇时不得自动合并 | 导入时每条记录固定生成一个 `origin=record` 的独立实体；候选项仅计算、不落盘 | `internal/archive/importer.go`；`TestReplayCreatesIndependentEntitiesAndIsIdempotent` |
| 合并实体展开每条原名与来源 | `ExpandEntity` 返回 `members[]`，保留 `name`、`sourceId`、完整 `source`、`context`、`time` | `internal/model/view.go`；`TestMergeExpandsSourcesAndRestoreRecoversTimelines` |
| 拆分恢复各自时间线 | `split --restore` 只恢复直接父实体，父实体 `RecordIDs` 未改动；时间线由这些记录重新派生 | `internal/archive/operations.go`；测试比较合并前后 `[]TimelineEntry` 深度相等 |
| 无法追溯的关联只作提示 | 候选项 `hint=true`，缺引用时 `traceable=false`；合并拒绝未知 `--cite`、实体引用和无覆盖引用 | `internal/candidates`、`internal/archive/evidence.go`；`TestUntraceableSourceMakesCandidateHintOnly`、`TestMergeRequiresTraceableEvidenceAndLeavesNoFact` |
| 跨年代资料本地 mock 重放 | 内嵌 `replay.json`，覆盖 1900-1985 的同名人物、简写地名与年代断层；批次按 ID + 文件 SHA-256 幂等 | `internal/mockdata/replay.json`；`TestReplayCreatesIndependentEntitiesAndIsIdempotent` |
| 合并依据、修订链、访问出处长期保留 | 单文件 JSON 保存 `records/sources/entities/batches/revisions/access`；修订链与访问链各自哈希串联 | `internal/store`、`internal/model/chain.go`；`verify` 与 `TestChainDetectsTampering` |
| 来源/上下文/时间先形成候选 | 导入即形成独立候选实体；`candidates` 按规范化同名成对比较来源交集、上下文、时间重叠/间隔 | `internal/candidates/candidates.go`；`TestCandidatesAreHintsWithSignals` |
| 人工合并或拆分，无法唯一识别保持独立 | 无自动合并代码路径；合并/拆分均为 CLI 命令；证据不通过时事务不落盘 | `internal/archive/operations.go`；`TestMergeRequiresTraceableEvidenceAndLeavesNoFact` |

## Mock 场景

`internal/mockdata/replay.json` 固定包含 13 条记录、9 个来源：

| 场景 | 记录 | 候选判断 |
| --- | --- | --- |
| 同校同职务、同来源、时间重叠 | `李伟` 1912-1915 / 1914 | `strong_hint`，仍不自动合并 |
| 同上下文、不同来源、时间接近 | `李伟` 1912-1915 / 1913 家书 | `moderate_hint` |
| 相邻年份、上下文相同 | `李伟` 1913 / 1914 | `temporal_proximity_hint` |
| 同名但跨 67 年、地域/职业不同 | `李伟` 1912 / 1982 工程师 | `likely_distinct` |
| 同名同时期、学校/纱厂上下文冲突 | `王秀英` 1930 / 1931 | `name_only_hint`，需人工判断 |
| 简写地名同名、不同省域和年代 | `朝阳` 热河 / 北京，`赵州` 直隶 / 云南 | 时间不重叠时标为 `likely_distinct` |
| 唯一记录 | `周明` 1954 | 保持独立，无可合并对象 |

“李 伟”和“李伟”只做去空格/全半角/大小写规范化，不推断别名；原始
`name` 始终原样保留。

## 数据与事务语义

默认档案是 `artifacts/archive.json`：

```text
{
  "schema": "archive-entity-resolution/v1",
  "sources":   [ 来源引用、馆藏、档号、访问时间 ],
  "records":   [ 不可变原始观测：name/context/time/sourceId ],
  "entities":  [ 独立候选、合并节点、拆分节点；父链与状态 ],
  "batches":   [ 幂等重放凭据：batchId + fileSha256 ],
  "revisions": [ 领域修订：actor/action/input/output/basis/citations/hash ],
  "access":    [ 访问出处：actor/action/subject/detail/hash ]
}
```

- **原子写**：同目录临时文件 + `fsync` + `rename`；保存前保留 `archive.json.bak`；
  侧车 `.lock` 文件串行化跨进程写入。
- **哈希链**：修订与访问各有一条 `prevHash -> hash` 链，`verify` 重算；
  链损坏时拒绝继续修改。
- **证据门槛**：`merge` / `split` 至少一条 `--basis` 和一条可解析 `--cite`；
  合并要求每个输入实体都被某条 `record:` 或 `source:` 引用覆盖。
  未知引用、`entity:` 引用和未覆盖输入直接失败，事务不会写回。
- **可逆恢复**：`--restore` 只接受 active、`origin=merge` 且父实体仍指向它的节点；
  若先做过 `--extract`，记录集合已改变，恢复会被拒绝以避免重复记录。
- **独立提取**：`--extract` 按精确 `recordId` 移动记录；新实体时间线只包含
  被移动的记录，剩余实体只包含未移动的记录。

## 包结构

- `internal/model`：领域类型、名称规范化、时间比较、视图展开、哈希链
- `internal/store`：原子 JSON 文件、备份、进程锁
- `internal/archive`：导入/重放、证据解析、人工合并/拆分
- `internal/candidates`：成对候选提示与来源/上下文/时间信号
- `internal/mockdata`：内嵌跨年代 mock
- `internal/cli` + `cmd/archive`：命令行、JSON/表格输出
- `scripts/demo.sh`：一键演示

## 验证

```bash
go test ./...
go test -race ./...
```

关键测试覆盖：

- 重放两次不新增记录或修订；
- 13 条记录保持 13 个独立 active 实体；
- 合并后成员保留 `李伟` 与 `李 伟` 两种原名及其来源；
- 拆分后父实体时间线与合并前逐项相等；
- 不存在的引用、实体引用、缺依据、缺逐父覆盖均被拒绝且不留下修订/访问；
- 篡改任一修订字段会被哈希链识别；
- CLI 完整跑通 replay -> candidates -> merge -> show -> restore -> verify。
