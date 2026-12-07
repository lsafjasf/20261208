# 20261208

Repository initialized for 20261208.

## lessonrev — 教案版本差异重放工具

Go 1.24，仅标准库。课程标准/先修要求更新后，重放本地 mock 版本差异，
沿 目标 -> 章节 -> 活动依赖 传播影响，列出待修订范围；课堂证据、资源迁移、
教师确认统一存入 `data/store.json`。已完成课堂保持原记录，按当时目标解释。

```sh
go build -o lessonrev .
./lessonrev replay                       # 重放版本差异，列出待修订范围
./lessonrev migrate  -plan PLAN-A        # 替换活动前逐项迁移材料/任务引用
./lessonrev evidence -class CLS-1 -note "课堂观察记录"
./lessonrev confirm  -plan PLAN-A -teacher 王老师
./lessonrev report                       # 查看 JSON 存储
```
