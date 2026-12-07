// Command fieldmap maintains semantic field aliases and table schema versions,
// records human confirmation gates, and enables gated downstream queries.
//
// It uses only the Go 1.24 standard library.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"fieldmap/internal/demo"
	"fieldmap/internal/fieldmap"
	"fieldmap/internal/mockdata"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		return runDemo(nil)
	}
	switch args[0] {
	case "demo":
		return runDemo(args[1:])
	case "scan":
		return runScan(args[1:])
	case "confirm":
		return runConfirm(args[1:])
	case "separate":
		return runSeparate(args[1:])
	case "query":
		return runQuery(args[1:])
	case "status":
		return runStatus(args[1:])
	case "-h", "--help", "help":
		usage(os.Stdout)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n\n", args[0])
		usage(os.Stderr)
		return 2
	}
}

func usage(w *os.File) {
	fmt.Fprintln(w, `fieldmap — 字段语义别名、表结构版本与人工确认闸门

用法:
  fieldmap [demo] [-state artifacts/field_mapping_ledger.json] [-report artifacts/field_mapping_report.json]
  fieldmap scan [-state PATH]
  fieldmap confirm -state PATH -candidate CANDIDATE_ID \
    -reviewer NAME -meaning MEANING -unit UNIT -grain GRAIN [-note TEXT]
  fieldmap separate -state PATH -candidate CANDIDATE_ID [-reviewer NAME] [-reason TEXT]
  fieldmap query [-state PATH] [-metric avg_order_gmv]
  fieldmap status [-state PATH] [-json]

不带子命令时运行完整本地 mock 演示，并生成 JSON 账本与报告。`)
}

func runDemo(args []string) int {
	flags := flag.NewFlagSet("demo", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	statePath := flags.String("state", demo.DefaultLedgerPath, "映射账本 JSON 路径")
	reportPath := flags.String("report", demo.DefaultReportPath, "端到端报告 JSON 路径")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	result, err := demo.RunWithOptions(demo.Options{
		LedgerPath: *statePath,
		ReportPath: *reportPath,
		Now:        time.Now(),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "演示执行失败: %v\n", err)
		return 1
	}
	summary := result.Report.Summary
	fmt.Printf("字段映射演示完成\n")
	fmt.Printf("账本: %s\n", *statePath)
	fmt.Printf("报告: %s\n", *reportPath)
	fmt.Printf("Schema=%d 字段=%d 候选=%d 推荐=%d\n",
		summary.SchemaCount, summary.FieldCount, summary.CandidateCount, summary.RecommendedCount)
	fmt.Printf("确认映射=%d 保持分离=%d 失败确认尝试=%d 阻断查询=%d 放行查询=%d\n",
		summary.ConfirmedMappingCount, summary.SeparatedMappingCount,
		summary.FailedAttemptCount, summary.BlockedQueryCount, summary.AllowedQueryCount)
	for _, pair := range result.Report.StaleSplitBeforeConfirmation {
		fmt.Printf("旧标识拆分: %s | %s sum=%v/distinct=%d  vs  %s sum=%v/distinct=%d\n",
			pair.CanonicalMeaning,
			pair.Source.Ref.Display(), pair.Source.NumericSum, pair.Source.DistinctValues,
			pair.Target.Ref.Display(), pair.Target.NumericSum, pair.Target.DistinctValues)
	}
	if result.Report.FinalQuery != nil && result.Report.FinalQuery.Value != nil {
		fmt.Printf("合并查询 %s=%v %s（分子=%.2f，分母=%d 个去重订单）\n",
			result.Report.FinalQuery.MetricID, *result.Report.FinalQuery.Value,
			result.Report.FinalQuery.Unit, result.Report.FinalQuery.NumeratorTotal,
			result.Report.FinalQuery.DenominatorTotal)
	}
	return 0
}

func loadOrInitLedger(path string) (*fieldmap.Ledger, error) {
	ledger, err := fieldmap.LoadLedger(path)
	if err == nil {
		ledger.Catalog = mockdata.FullCatalog()
		ledger.Lexicon = mockdata.Lexicon()
		if len(ledger.Routes) == 0 {
			ledger.Routes = mockdata.MetricRoutes()
		}
		return ledger, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	ledger = fieldmap.NewLedger(mockdata.UID, mockdata.FullCatalog(), mockdata.Lexicon(), time.Now())
	ledger.Routes = mockdata.MetricRoutes()
	return ledger, nil
}

func writeJSON(value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = os.Stdout.Write(data)
	return err
}
