package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"fieldmap/internal/fieldmap"
	"fieldmap/internal/mockdata"
)

func runScan(args []string) int {
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	path := flags.String("state", fieldmap.DefaultLedgerPath, "映射账本 JSON 路径")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	ledger, err := loadOrInitLedger(*path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载账本失败: %v\n", err)
		return 1
	}
	ledger.SyncCandidates(time.Now())
	if err := fieldmap.SaveLedger(ledger, *path); err != nil {
		fmt.Fprintf(os.Stderr, "保存扫描结果失败: %v\n", err)
		return 1
	}
	recommended := 0
	for _, candidate := range ledger.Candidates {
		if candidate.Recommended {
			recommended++
		}
		fmt.Printf("%s %s %s -> %s dimMatch=%t recommended=%t\n",
			candidate.ID, candidate.Kind, candidate.Source.Display(), candidate.Target.Display(),
			candidate.DimensionMatch, candidate.Recommended)
	}
	fmt.Printf("扫描完成: 候选=%d 推荐=%d 账本=%s\n", len(ledger.Candidates), recommended, *path)
	return 0
}

func runConfirm(args []string) int {
	flags := flag.NewFlagSet("confirm", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	path := flags.String("state", fieldmap.DefaultLedgerPath, "映射账本 JSON 路径")
	candidateID := flags.String("candidate", "", "候选 ID")
	reviewer := flags.String("reviewer", mockdata.Reviewer, "人工确认人")
	meaning := flags.String("meaning", "", "确认的字段含义")
	unit := flags.String("unit", "", "确认的单位")
	grain := flags.String("grain", "", "确认的粒度")
	note := flags.String("note", "", "确认备注")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *candidateID == "" || *meaning == "" || *unit == "" || *grain == "" {
		fmt.Fprintln(os.Stderr, "confirm 必须提供 -candidate、-meaning、-unit 和 -grain")
		return 2
	}
	ledger, err := fieldmap.LoadLedger(*path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载账本失败: %v\n", err)
		return 1
	}
	review := fieldmap.Review{
		Reviewer:  *reviewer,
		Meaning:   *meaning,
		Unit:      *unit,
		Grain:     *grain,
		Note:      *note,
		DecidedAt: time.Now().UTC().Format(time.RFC3339),
	}
	mapping, confirmErr := ledger.ConfirmCandidate(*candidateID, review, time.Now())
	if saveErr := fieldmap.SaveLedger(ledger, *path); saveErr != nil {
		fmt.Fprintf(os.Stderr, "保存账本失败: %v\n", saveErr)
		return 1
	}
	if confirmErr != nil {
		fmt.Fprintf(os.Stderr, "人工确认未通过: %v\n", confirmErr)
		fmt.Fprintf(os.Stderr, "失败尝试已持续保留在: %s\n", *path)
		return 2
	}
	fmt.Printf("映射已确认: id=%s status=%s\n", mapping.ID, mapping.Status)
	fmt.Printf("对应关系: %s -> %s\n", mapping.Source.Display(), mapping.Target.Display())
	return 0
}

func runSeparate(args []string) int {
	flags := flag.NewFlagSet("separate", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	path := flags.String("state", fieldmap.DefaultLedgerPath, "映射账本 JSON 路径")
	candidateID := flags.String("candidate", "", "候选 ID")
	reviewer := flags.String("reviewer", mockdata.Reviewer, "决策人")
	reason := flags.String("reason", "含义、单位或粒度不一致；同名跨表字段保持分开。", "分离原因")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *candidateID == "" {
		fmt.Fprintln(os.Stderr, "separate 必须提供 -candidate")
		return 2
	}
	ledger, err := fieldmap.LoadLedger(*path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载账本失败: %v\n", err)
		return 1
	}
	mapping, err := ledger.DecideSeparate(*candidateID, *reviewer, "keep_separate", *reason, fieldmap.MappingSeparated, time.Now())
	if err != nil {
		fmt.Fprintf(os.Stderr, "记录分离决策失败: %v\n", err)
		return 1
	}
	if err := fieldmap.SaveLedger(ledger, *path); err != nil {
		fmt.Fprintf(os.Stderr, "保存账本失败: %v\n", err)
		return 1
	}
	fmt.Printf("候选已保持分离: mapping=%s status=%s\n", mapping.ID, mapping.Status)
	return 0
}

func runQuery(args []string) int {
	flags := flag.NewFlagSet("query", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	path := flags.String("state", fieldmap.DefaultLedgerPath, "映射账本 JSON 路径")
	metricID := flags.String("metric", "avg_order_gmv", "指标路由 ID")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	ledger, err := fieldmap.LoadLedger(*path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载账本失败: %v；请先运行 fieldmap demo 或 scan\n", err)
		return 1
	}
	result, queryErr := fieldmap.RunQuery(ledger, mockdata.Records(), *metricID, time.Now())
	if err := fieldmap.SaveLedger(ledger, *path); err != nil {
		fmt.Fprintf(os.Stderr, "保存查询审计失败: %v\n", err)
		return 1
	}
	if result != nil {
		if err := writeJSON(result); err != nil {
			fmt.Fprintf(os.Stderr, "输出查询结果失败: %v\n", err)
			return 1
		}
	}
	if queryErr != nil {
		if errors.Is(queryErr, fieldmap.ErrQueryDisabled) {
			fmt.Fprintf(os.Stderr, "下游查询未启用: %s\n", result.BlockReason)
			return 3
		}
		fmt.Fprintf(os.Stderr, "查询失败: %v\n", queryErr)
		return 1
	}
	return 0
}

func runStatus(args []string) int {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	path := flags.String("state", fieldmap.DefaultLedgerPath, "映射账本 JSON 路径")
	asJSON := flags.Bool("json", false, "输出完整账本 JSON")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	ledger, err := fieldmap.LoadLedger(*path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载账本失败: %v\n", err)
		return 1
	}
	if *asJSON {
		if err := writeJSON(ledger); err != nil {
			fmt.Fprintf(os.Stderr, "输出账本 JSON 失败: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Printf("账本 %s\nUID=%s updatedAt=%s\n", *path, ledger.UID, ledger.UpdatedAt)
	fmt.Printf("候选=%d 映射=%d 路由=%d 查询审计=%d\n",
		len(ledger.Candidates), len(ledger.Mappings), len(ledger.Routes), len(ledger.QueryAudit))
	writer := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "MAPPING_ID\tSTATUS\tKIND\tSOURCE\tTARGET")
	for _, mapping := range ledger.SortedMappings() {
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n",
			mapping.ID, mapping.Status, mapping.Kind, mapping.Source.Display(), mapping.Target.Display())
	}
	_ = writer.Flush()
	return 0
}
