package cli

import (
	"flag"
	"fmt"
	"strings"

	"evidenceledger/internal/attachment"
	"evidenceledger/internal/coverage"
	"evidenceledger/internal/domain"
	"evidenceledger/internal/signoff"
	"evidenceledger/internal/store"
)

func cmdReplace(dataStore *store.Store, args []string) error {
	flags := flag.NewFlagSet("replace-attachment", flag.ContinueOnError)
	attachmentID := flags.String("att", "", "附件 ID")
	version := flags.String("version", "", "新版本号")
	content := flags.String("content", "", "附件内容（用于生成校验值）")
	reason := flags.String("reason", "", "替换原因")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *attachmentID == "" || *version == "" {
		return fmt.Errorf("replace-attachment 需要 -att 与 -version 参数")
	}

	registry, err := dataStore.LoadRegistry()
	if err != nil {
		return err
	}
	updated, err := attachment.NewService(registry, dataStore).
		Replace(*attachmentID, *version, *content, *reason)
	if err != nil {
		return err
	}
	current, _ := updated.Current()
	fmt.Printf("附件 %s 当前版本: %s；旧引用已保留但不再计入覆盖\n", updated.ID, current.Version)
	return nil
}

func cmdSignOff(dataStore *store.Store, args []string) error {
	flags := flag.NewFlagSet("signoff", flag.ContinueOnError)
	metricID := flags.String("metric", "", "指标 ID")
	owner := flags.String("owner", "", "负责人")
	decision := flags.String("decision", "approved", "approved 或 rejected")
	reason := flags.String("reason", "", "签核理由")
	basis := flags.String("basis", "", "逗号分隔的证据引用 ID")
	confirmed := flags.Bool("confirmed", false, "负责人是否已确认")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *metricID == "" || *owner == "" {
		return fmt.Errorf("signoff 需要 -metric 与 -owner 参数")
	}

	registry, err := dataStore.LoadRegistry()
	if err != nil {
		return err
	}
	request := signoff.Request{
		MetricID:  *metricID,
		Owner:     *owner,
		Decision:  *decision,
		Reason:    *reason,
		BasisRefs: splitCSV(*basis),
		Confirmed: *confirmed,
	}
	record, err := signoff.NewService(registry, dataStore).Record(request)
	if err != nil {
		return err
	}
	fmt.Printf("签核 %s 已保存；confirmed=%v\n", record.ID, record.Confirmed)
	if !record.Confirmed {
		fmt.Println("负责人尚未确认，缺口不会关闭")
	}
	return nil
}

func cmdManifest(dataStore *store.Store) error {
	revisions, err := dataStore.LoadAttachmentManifest()
	if err != nil {
		return err
	}
	for _, revision := range revisions {
		fmt.Printf("版本 #%d %s 原因=%s\n", revision.Revision, revision.RecordedAt.Format("2006-01-02T15:04:05Z"), revision.Reason)
		for _, entry := range revision.Attachments {
			fmt.Printf("  - %s(%s) 当前=%s 已替换=%s\n",
				entry.AttachmentID, entry.Name, entry.CurrentVersion, strings.Join(entry.SupersededVersions, ","))
		}
	}
	return nil
}

func printReport(report coverage.Report) {
	for _, assessment := range report.Metrics {
		status := string(assessment.Status)
		if assessment.GapStatus == domain.GapClosed {
			status = "covered/gap-closed"
		}
		fmt.Printf("指标 %s (%s): %s，有效证据 %d 处，失效引用 %d 处\n",
			assessment.Metric.ID, assessment.Metric.Name, status,
			len(assessment.ActiveRefs), len(assessment.ExcludedRefs))
		for _, reason := range assessment.GapReasons {
			fmt.Println("  缺口:", reason)
		}
		for _, reason := range assessment.ReopenedReasons {
			fmt.Println("  重开:", reason)
		}
	}
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
