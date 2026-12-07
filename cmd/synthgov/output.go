package main

import (
	"encoding/json"
	"fmt"
	"os"

	"synthgov/internal/governance"
	"synthgov/internal/privacy"
)

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func printReport(r privacy.Report) {
	status := "PASS"
	if !r.Passed {
		status = "FAIL"
	}
	fmt.Printf("== 隐私检查 %s [%s] ==\n", r.BatchID, status)
	d := r.Distribution
	fmt.Printf("分布: 类别TVD=%.3f 城市TVD=%.3f 年龄均值偏差=%.2f\n",
		d.CategoryTVD, d.CityTVD, d.AgeMeanDelta)
	fmt.Printf("重复指纹: %d 条；敏感命中: %d 条\n", len(r.Duplicates), len(r.Sensitive))
	for _, f := range r.Findings {
		fmt.Printf("  - [%s/%s] %s\n", f.Severity, f.Check, f.Message)
	}
	fmt.Println()
}

func printDecision(d governance.Decision) {
	verdict := "拒绝"
	if d.Allowed {
		verdict = "放行"
	}
	fmt.Printf("[%s] 批次=%s 用途=%s 接收方=%s\n", verdict, d.BatchID, d.Purpose, d.Recipient)
	for _, reason := range d.Reasons {
		fmt.Printf("    · %s\n", reason)
	}
}
