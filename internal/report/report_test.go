package report

import (
	"testing"
	"time"

	"evidencechain/internal/domain"
)

func at(hour int) time.Time {
	return time.Date(2026, 12, 8, hour, 0, 0, 0, time.UTC)
}

func machine(text string, conf float64, pending bool) *domain.MachineTranscript {
	return &domain.MachineTranscript{Text: text, Confidence: conf, ModelVersion: "v"}
}

func TestBuildConsistencyDetectsChainConflictAndAgreement(t *testing.T) {
	now := at(9)
	fragments := []domain.Fragment{
		{
			ID: "a", Anchor: domain.ChainAnchor{Topic: "T", Person: "P", Time: at(10)},
			Status: domain.StatusActive, Machine: machine("需求变更太频繁。", 0.95, false),
		},
		{
			ID: "b", Anchor: domain.ChainAnchor{Topic: "T", Person: "P", Time: at(10)},
			Status:  domain.StatusActive,
			Machine: machine("嗯，需求变更 太频繁", 0.9, false), // equal after normalization
		},
		{
			ID: "c", Anchor: domain.ChainAnchor{Topic: "T", Person: "P", Time: at(10)},
			Status: domain.StatusActive, Machine: machine("供应商物料延迟", 0.9, false),
		},
		{
			// Unreviewed pending-only fragment must not enter evidence groups.
			ID: "d", Anchor: domain.ChainAnchor{Topic: "T", Person: "P", Time: at(10)},
			Status: domain.StatusPending, Machine: nil,
		},
	}

	rep := BuildConsistency("iv", fragments, now)
	if len(rep.Conflicts) != 1 {
		t.Fatalf("want 1 conflict group, got %d", len(rep.Conflicts))
	}
	c := rep.Conflicts[0]
	if len(c.FragmentIDs) != 3 {
		t.Fatalf("conflict group fragments = %v", c.FragmentIDs)
	}
	if len(rep.Consistent) != 0 {
		t.Fatalf("all three claims share one chain, expected no separate consistent group: %+v", rep.Consistent)
	}

	// Normalization: punctuation, spaces and fillers disappear.
	if got := normalize("嗯，需求 变更[?]！"); got != "需求变更" {
		t.Fatalf("normalize = %q", got)
	}
}

func TestBuildSummaryPreservesManualExcerpt(t *testing.T) {
	fragments := []domain.Fragment{
		{
			ID: "a", Anchor: domain.ChainAnchor{Topic: "T", Person: "P", Time: at(10)},
			Status:  domain.StatusActive,
			Machine: machine("新机器文本", 0.99, false),
			Pending: machine("待复核文本", 0.99, false),
			Human: &domain.HumanExcerpt{
				Text: "人工摘录原文", Viewpoint: "观点", Locked: true,
			},
		},
	}
	summary := BuildSummary("iv", fragments, at(11))
	if len(summary.Items) != 1 {
		t.Fatalf("items = %d", len(summary.Items))
	}
	item := summary.Items[0]
	if item.ManualExcerpt != "人工摘录原文" || !item.ExcerptLocked || item.ManualViewpoint != "观点" {
		t.Fatalf("manual excerpt lost in summary: %+v", item)
	}
	if !item.HasPending || item.ActiveText != "新机器文本" {
		t.Fatalf("machine state wrong in summary: %+v", item)
	}
}
