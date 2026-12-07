# 20261208

Repository initialized for 20261208.

## recon — 报表差额核对工具

Go 1.24、仅标准库。规则：

- 差额视图必须同时带筛选范围与最后入库时间，任一缺失即回退原始查询，不用估算值补洞。
- 同一指标对不上时先查快照，再把口径、时区、生成时点一起比较，输出差额来源。
- 迟到数据只生成补充版本（supplemental），已发布内容不被覆盖。
- 跨日 / 跨时区样例由本地 mock 重放；核销依据与历史结论并列存放在 JSON 文件中。

```sh
go build -o recon ./cmd/recon
./recon replay -dir data                       # 本地 mock 重放跨日/跨时区样例
./recon diff -dir data -a 'daily-sales@Asia/Shanghai:1' -b 'daily-sales@UTC:1'
./recon ingest -dir data -file testdata/late-report.json
./recon reconcile -dir data -a 'daily-sales@Asia/Shanghai:1' -b 'daily-sales@Asia/Shanghai:2' -conclusion '...'
```

测试：`go test ./...`
