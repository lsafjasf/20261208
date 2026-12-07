package gate

import (
	"strings"
	"testing"
	"time"

	"attribution/internal/domain"
	"attribution/internal/mockdata"
)

func testRun() *domain.Run {
	// RUN-0004-style current run for CASE-2026-12-06_gmv.
	return &domain.Run{
		RunID: "RUN-0004", WindowID: "2026-12-06", Metric: "gmv",
		Explanations: []domain.Explanation{
			{Seq: 1, Cause: domain.CauseLateData, Title: domain.CauseTitles[domain.CauseLateData],
				RequiredWindow: "2026-12-06", RequiredSource: "ingest_pipeline"},
			{Seq: 2, Cause: domain.CauseCaliberAdjust, RequiredWindow: "2026-12-06", RequiredSource: "caliber_registry"},
			{Seq: 3, Cause: domain.CauseBusiness, RequiredWindow: "2026-12-06", RequiredSource: "marketing_calendar"},
			{Seq: 4, Cause: domain.CauseUnresolved},
		},
	}
}

func testCase() *domain.Case {
	return &domain.Case{CaseID: "CASE-2026-12-06_gmv", WindowID: "2026-12-06", Metric: "gmv"}
}

func TestGateAcceptsWindowAndSourceMatch(t *testing.T) {
	res := Evaluate(Input{
		Case: testCase(), Run: testRun(), Cause: domain.CauseLateData,
		CitedEvidence: []string{"EV-LATE-RECEIPT-1206"}, Reviewer: "analyst.lin",
		SubmittedAt: time.Date(2026, 12, 8, 9, 0, 0, 0, time.FixedZone("CST", 8*3600)),
		Seq:         3, AllEvidence: mockdata.Evidence(),
	})
	c := res.Confirmation
	if !c.Accepted || c.CaseStatusAfter != domain.CaseConfirmed {
		t.Fatalf("expected accepted confirmation, got accepted=%v status=%s gaps=%v", c.Accepted, c.CaseStatusAfter, c.Gaps)
	}
	if len(c.QualifyingEvidenceIDs) != 1 || c.QualifyingEvidenceIDs[0] != "EV-LATE-RECEIPT-1206" {
		t.Fatalf("qualifying = %v", c.QualifyingEvidenceIDs)
	}
	chk := c.GateChecks[0]
	if !chk.BothHit || !chk.WindowHit || !chk.SourceHit {
		t.Fatalf("check = %+v", chk)
	}
	if len(c.EvidenceChain) != 1 || c.EvidenceChain[0].EvidenceID != "EV-LATE-RECEIPT-1206" {
		t.Fatalf("evidence chain = %+v", c.EvidenceChain)
	}
	if c.ConfirmationID != "CONF-0003" {
		t.Fatalf("id = %s", c.ConfirmationID)
	}
}

func TestGateRejectsCrossSourceAndCrossWindow(t *testing.T) {
	res := Evaluate(Input{
		Case: testCase(), Run: testRun(), Cause: domain.CauseLateData,
		CitedEvidence: []string{"EV-MANUAL-1206", "EV-INGEST-RECEIPT-1207"},
		Reviewer:      "analyst.lin", Seq: 2, AllEvidence: mockdata.Evidence(),
	})
	c := res.Confirmation
	if c.Accepted || c.CaseStatusAfter != domain.CasePending {
		t.Fatalf("expected rejection, got accepted=%v", c.Accepted)
	}
	if len(c.GateChecks) != 2 {
		t.Fatalf("checks = %d", len(c.GateChecks))
	}
	first, second := c.GateChecks[0], c.GateChecks[1]
	if first.WindowHit != true || first.SourceHit != false || first.BothHit != false {
		t.Fatalf("manual note check = %+v", first)
	}
	if second.WindowHit != false || second.SourceHit != true || second.BothHit != false {
		t.Fatalf("receipt check = %+v", second)
	}
	if len(res.MissingDims) != 2 || res.MissingDims[0] != "window" || res.MissingDims[1] != "source" {
		t.Fatalf("missing dims = %v", res.MissingDims)
	}
	if len(res.GapDetails) != 2 {
		t.Fatalf("gap details = %v", res.GapDetails)
	}
	joined := JoinGaps(res.GapDetails)
	if !strings.Contains(joined, "EV-MANUAL-1206") || !strings.Contains(joined, "ops_manual") ||
		!strings.Contains(joined, "EV-INGEST-RECEIPT-1207") || !strings.Contains(joined, "2026-12-07") {
		t.Fatalf("joined gap detail missing dimensions: %s", joined)
	}
}

func TestGateSourceMismatchForCaliberWithTraffic(t *testing.T) {
	run := &domain.Run{Explanations: []domain.Explanation{
		{Seq: 2, Cause: domain.CauseCaliberAdjust, RequiredWindow: "2026-12-07", RequiredSource: "caliber_registry"},
	}}
	c := &domain.Case{CaseID: "CASE-2026-12-07_gmv", WindowID: "2026-12-07"}
	res := Evaluate(Input{
		Case: c, Run: run, Cause: domain.CauseCaliberAdjust,
		CitedEvidence: []string{"EV-TRAFFIC-1207"}, Seq: 6, AllEvidence: mockdata.Evidence(),
	})
	if res.Confirmation.Accepted {
		t.Fatal("traffic report must not fix caliber_adjustment")
	}
	if len(res.MissingDims) != 1 || res.MissingDims[0] != "source" {
		t.Fatalf("missing dims = %v", res.MissingDims)
	}
}

func TestGateUnknownEvidenceAndCause(t *testing.T) {
	res := Evaluate(Input{
		Case: testCase(), Run: testRun(), Cause: domain.CauseLateData,
		CitedEvidence: []string{"EV-NOPE"}, Seq: 9, AllEvidence: mockdata.Evidence(),
	})
	if res.Confirmation.Accepted || res.Confirmation.GateChecks[0].Found {
		t.Fatal("unknown evidence must fail the gate")
	}
}
