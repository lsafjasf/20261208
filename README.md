# 20261208

学生问题语义聚类原型。仅使用 Go 1.24 标准库，语义标注与相似度全部由
本地 mock 提供，无网络、无随机，相同输入产生完全一致的结果。

## 设计约束与落点

1. **按课程、章节、语义三层聚类**：课程与章节是硬边界，语义（mock 概念
   + 阈值内措辞相似度）只在同一 `(课程, 章节)` 内生效，见
   `internal/cluster/engine.go`。
2. **Go 1.24 标准库即可拆分/合并**：`internal/ops` 提供多义拆分、
   同课程合并、合并簇拆回，全部基于标准库，无第三方依赖。
3. **人工命名不随重跑消失**：命名挂在确定性 `Signature`
   （`课程|章节|概念` 的哈希）上，重跑生成同签名簇时自动挂回，
   见 `internal/ops/naming.go`。
4. **阈值调整保留原课程与时间**：重跑只重建簇，问题事实层
   （`CourseID`、`AskedAt`）永不改写，测试 `TestQuestionCoordinatesImmutableAcrossRerun` 守护。
5. **合并结果可拆回细组**：被合并细簇完整写入 `archivedClusters`，
   `SplitMerged` 原样恢复成员、代表、命名。
6. **跨课程候选只作旁证**：`internal/evidence` 产出的链接单独存放，
   不喂给聚簇引擎；跨课程合并在 `Merge` 中直接拒绝。
7. **同措辞不同概念缺口**：如 Go 课程的“指针地址”与 OS 课程的
   “虚拟内存地址映射”落在不同课程簇，仅在旁证中互相提示。
8. **多义词由本地 mock 构造**：未消歧问题先进“待消歧”簇，
   `SplitPolysemy` 依据 mock 上下文规则拆分；拆分依据（规则来源、
   上下文词元、成员）写入簇的 `splitBasis`，代表选择规则写入
   `representative`，均随 JSON 保留。

## 目录

- `internal/domain`：工程、问题、簇、归档、操作留痕的数据模型
- `internal/mocksem`：本地分词、Jaccard 相似度、多义语义规则
- `internal/cluster`：确定性签名、代表选择、三层聚簇引擎
- `internal/ops`：人工命名、合并、多义拆分、阈值重跑
- `internal/evidence`：跨课程旁证链接（不参与聚簇）
- `internal/store`：工程 JSON 原子读写（临时文件 + rename）
- `internal/seed`：本地 mock 数据集
- `cmd/demo`：端到端演示

## 运行

```bash
go test ./...
go run ./cmd/demo -scenario full             # 完整工作流
go run ./cmd/demo -scenario polysemy_split   # 多义簇拆分 + 人工命名
go run ./cmd/demo -scenario merge_unmerge    # 同课程合并、跨课程拦截、拆回
go run ./cmd/demo -scenario threshold        # 阈值收紧再恢复，验证坐标不变
go run ./cmd/demo -scenario cross_course     # 仅生成跨课程旁证
```

产物原子写入 `data/project.json`。
