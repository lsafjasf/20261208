package handoff

import (
	"fmt"
	"slices"
	"time"
)

// DefaultEscalationWindowDays is how close a sunset date may be before a
// still-pending replacement is escalated from "pending supplement" to a
// blocking condition.
const DefaultEscalationWindowDays = 14

// Finding codes are stable identifiers for machine consumption.
const (
	CodeReceiptMissing       = "receipt_missing"
	CodeReceiptUnconfirmed   = "receipt_unconfirmed"
	CodeReceiptDuplicate     = "receipt_duplicate"
	CodeReceiptIncomplete    = "receipt_incomplete"
	CodeReceiptOrphan        = "receipt_orphan"
	CodeReceiptScopeMismatch = "receipt_scope_mismatch"
	CodePermissionDenied     = "permission_denied"
	CodeVersionMissing       = "version_missing"
	CodeVersionUnverified    = "version_unverified"
	CodeVersionStale         = "version_stale"
	CodeVersionUnpinned      = "version_unpinned"
	CodeDocumentNotInScope   = "document_not_in_scope"
	CodeLifecycleMissing     = "lifecycle_missing"
	CodeLifecycleState       = "lifecycle_state_invalid"
	CodeLifecycleDateMissing = "lifecycle_date_missing"
	CodeLifecycleDateInvalid = "lifecycle_date_invalid"
	CodeLifecycleRetired     = "lifecycle_retired"
	CodeLifecycleExpired     = "lifecycle_expired"
	CodeReplacementMissing   = "replacement_missing"
	CodeReplacementOrphan    = "replacement_orphan"
	CodeReplacementGap       = "replacement_gap_blocking"
	CodeReplacementGapOpen   = "replacement_gap_open"
	CodeReplacementEscalated = "replacement_escalated"
	CodeAttachmentMissing    = "attachment_missing"
)

// Options controls time-sensitive evaluation.
type Options struct {
	Now                  time.Time
	EscalationWindowDays int
}

func (o Options) normalized() Options {
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	if o.EscalationWindowDays < 0 {
		o.EscalationWindowDays = 0
	}
	return o
}

func (a Access) allows(receiver string) bool {
	return a.Public || slices.Contains(a.AllowedTeams, receiver)
}

func utcDay(t time.Time) time.Time {
	year, month, day := t.UTC().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func parseDay(value string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", value, time.UTC)
}

func daysBetween(now, target time.Time) int {
	return int(target.Sub(now).Hours() / 24)
}

func blocker(code, message string) Finding {
	return Finding{Code: code, Severity: SeverityBlocker, Message: message}
}

func warning(code, message string) Finding {
	return Finding{Code: code, Severity: SeverityWarning, Message: message}
}

func hasBlocker(findings []Finding) bool {
	for _, f := range findings {
		if f.Severity == SeverityBlocker {
			return true
		}
	}
	return false
}

func hasWarning(findings []Finding) bool {
	for _, f := range findings {
		if f.Severity == SeverityWarning {
			return true
		}
	}
	return false
}

func hasEscalation(findings []Finding) bool {
	for _, f := range findings {
		if f.Escalate {
			return true
		}
	}
	return false
}

// Evaluate cross-checks every task and document against receipts, ACLs,
// versions, lifecycle dates, replacement plans and the local attachment mock.
func Evaluate(in Inputs, resolver AttachmentResolver, opts Options) Report {
	opts = opts.normalized()
	now := utcDay(opts.Now)

	docs := make(map[string]*ScopeItem, len(in.Scope.Items))
	itemIDs := make(map[string]struct{}, len(in.Scope.Items))
	for i := range in.Scope.Items {
		item := &in.Scope.Items[i]
		itemIDs[item.ID] = struct{}{}
		if item.Kind == KindDocument {
			docs[item.ID] = item
		}
	}

	receipts := make(map[string]Receipt, len(in.Receipts.Receipts))
	duplicates := make(map[string]bool)
	var orphanReceipts []string
	for _, receipt := range in.Receipts.Receipts {
		if _, ok := itemIDs[receipt.ItemID]; !ok {
			orphanReceipts = append(orphanReceipts, receipt.ItemID)
			continue
		}
		if _, ok := receipts[receipt.ItemID]; ok {
			duplicates[receipt.ItemID] = true
			continue
		}
		receipts[receipt.ItemID] = receipt
	}

	report := Report{
		HandoffID:            in.Scope.HandoffID,
		GeneratedAt:          opts.Now.UTC().Format(time.RFC3339),
		Now:                  now.Format("2006-01-02"),
		EscalationWindowDays: opts.EscalationWindowDays,
		Items:                make([]ItemReport, 0, len(in.Scope.Items)),
		OrphanReceipts:       orphanReceipts,
		OrphanReplacements:   make([]string, 0),
		Warnings:             make([]Finding, 0),
	}
	for _, id := range orphanReceipts {
		report.Warnings = append(report.Warnings, warning(
			CodeReceiptOrphan,
			fmt.Sprintf("签收回执引用了交接范围之外的事项 %q", id),
		))
	}
	for docID := range in.Replacements.Documents {
		if _, ok := docs[docID]; !ok {
			report.OrphanReplacements = append(report.OrphanReplacements, docID)
		}
	}
	slices.Sort(report.OrphanReplacements)
	for _, docID := range report.OrphanReplacements {
		report.Warnings = append(report.Warnings, warning(
			CodeReplacementOrphan,
			fmt.Sprintf("替代材料关系引用了交接范围之外的文档 %q", docID),
		))
	}

	for i := range in.Scope.Items {
		item := &in.Scope.Items[i]
		receipt, hasReceipt := receipts[item.ID]
		itemReport := evaluateItem(item, receipt, hasReceipt, duplicates[item.ID], docs,
			in.Replacements.Documents, resolver, in.Scope.ReceiverTeam, now,
			opts.EscalationWindowDays)
		for _, finding := range itemReport.Findings {
			if finding.Severity == SeverityWarning {
				finding.ItemID = item.ID
				report.Warnings = append(report.Warnings, finding)
			}
		}
		report.Items = append(report.Items, itemReport)
		report.Summary.Total++
		switch itemReport.Status {
		case StatusReady:
			report.Summary.Ready++
		case StatusPendingSupplement:
			report.Summary.Pending++
		case StatusBlocked:
			report.Summary.Blocked++
		case StatusEscalated:
			report.Summary.Escalated++
		}
	}
	report.Summary.Warnings = len(report.Warnings)

	switch {
	case report.Summary.Escalated > 0:
		report.OverallStatus = StatusEscalated
	case report.Summary.Blocked > 0:
		report.OverallStatus = StatusBlocked
	case report.Summary.Pending > 0:
		report.OverallStatus = StatusPendingSupplement
	default:
		report.OverallStatus = StatusReady
	}
	report.CanProceed = report.OverallStatus != StatusBlocked && report.OverallStatus != StatusEscalated
	report.Complete = report.CanProceed && report.Summary.Pending == 0
	for _, item := range report.Items {
		if !item.Complete {
			report.Complete = false
			break
		}
	}
	return report
}

func mergeStrings(base []string, extra ...string) []string {
	seen := make(map[string]struct{}, len(base)+len(extra))
	for _, value := range base {
		seen[value] = struct{}{}
	}
	out := base
	for _, value := range extra {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
