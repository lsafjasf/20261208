package decisionchain

import (
	"fmt"
	"time"
)

type Issue struct {
	Code     string   `json:"code"`
	Severity string   `json:"severity"`
	Message  string   `json:"message"`
	IDs      []string `json:"ids,omitempty"`
	LinkIDs  []string `json:"linkIds,omitempty"`
}

type ValidationReport struct {
	Schema           string            `json:"schema"`
	GeneratedAt      string            `json:"generatedAt"`
	OK               bool              `json:"ok"`
	IssueCount       int               `json:"issueCount"`
	ErrorCount       int               `json:"errorCount"`
	WarningCount     int               `json:"warningCount"`
	Issues           []Issue           `json:"issues"`
	Counts           Counts            `json:"counts"`
	Overlaps         []Overlap         `json:"overlaps"`
	RevocationChecks []RevocationCheck `json:"revocationChecks"`
}

type RevocationCheck struct {
	RevocationID string           `json:"revocationId"`
	DecisionID   string           `json:"decisionId"`
	OK           bool             `json:"ok"`
	Impact       RevocationImpact `json:"impact"`
	Declared     RevocationImpact `json:"declared"`
	Issues       []Issue          `json:"issues"`
}

type issueCollector struct {
	issues []Issue
}

func (c *issueCollector) errorf(code, format string, args ...any) {
	c.issues = append(c.issues, Issue{Code: code, Severity: "error", Message: fmt.Sprintf(format, args...)})
}

func (c *issueCollector) warningf(code, format string, args ...any) {
	c.issues = append(c.issues, Issue{Code: code, Severity: "warning", Message: fmt.Sprintf(format, args...)})
}

func nonEmpty(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func Validate(ds *Dataset, now time.Time) *ValidationReport {
	idx := BuildIndex(ds)
	collector := &issueCollector{issues: []Issue{}}
	overlaps, err := DetectOverlaps(ds.Meetings)
	if err != nil {
		collector.errorf("invalid_timestamp", "重叠时段计算失败：%v", err)
		overlaps = nil
	}

	checkUniqueIDs(ds, collector)
	checkLinks(idx, collector)
	checkMeetings(ds, idx, overlaps, collector)
	checkActions(ds, idx, collector)
	checkAdjustments(ds, idx, collector)
	checkGovernance(ds, idx, collector)
	checkDependencyCycles(idx, collector)
	checkRevocations(ds, idx, collector)

	errorCount, warningCount := 0, 0
	for _, issue := range collector.issues {
		switch issue.Severity {
		case "error":
			errorCount++
		case "warning":
			warningCount++
		}
	}
	checks := buildRevocationChecks(ds, idx)
	return &ValidationReport{
		Schema:           schemaVersion,
		GeneratedAt:      formatTimestamp(now),
		OK:               errorCount == 0,
		IssueCount:       len(collector.issues),
		ErrorCount:       errorCount,
		WarningCount:     warningCount,
		Issues:           collector.issues,
		Counts:           DatasetCounts(ds, len(overlaps), len(collector.issues)),
		Overlaps:         overlaps,
		RevocationChecks: checks,
	}
}
