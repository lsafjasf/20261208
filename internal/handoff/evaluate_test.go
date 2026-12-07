package handoff

import (
	"testing"
	"time"
)

const testHandoff = "HO-TEST"

func testAccess() Access {
	return Access{AllowedTeams: []string{"team-b"}}
}

func testTask(id string, docs ...string) ScopeItem {
	return ScopeItem{
		ID:        id,
		Kind:      KindTask,
		Title:     id,
		Access:    testAccess(),
		Documents: docs,
	}
}

func testDocument(id, version, state, sunset string) ScopeItem {
	return ScopeItem{
		ID:      id,
		Kind:    KindDocument,
		Title:   id,
		Version: version,
		Access:  testAccess(),
		Lifecycle: &Lifecycle{
			State:      state,
			SunsetDate: sunset,
		},
	}
}

func confirmedReceipt(id string) Receipt {
	return Receipt{
		ItemID:    id,
		Confirmed: true,
		SignedBy:  "reviewer",
		SignedAt:  "2026-12-05",
	}
}

func testInputs(items []ScopeItem, receipts []Receipt, replacements map[string]DocumentReplacement) Inputs {
	return Inputs{
		Scope: Scope{
			HandoffID:    testHandoff,
			ReceiverTeam: "team-b",
			Items:        items,
		},
		Receipts: ReceiptFile{HandoffID: testHandoff, Receipts: receipts},
		Replacements: ReplacementFile{
			HandoffID: testHandoff,
			Documents: replacements,
		},
		Attachments: AttachmentInventory{Attachments: []Attachment{}},
	}
}

func testOptions() Options {
	return Options{
		Now:                  time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
		EscalationWindowDays: 14,
	}
}

func findItem(t *testing.T, report Report, id string) ItemReport {
	t.Helper()
	for _, item := range report.Items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("item %q not found in report", id)
	return ItemReport{}
}

func hasCode(findings []Finding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}

func TestUnconfirmedReceiptBlocksHandoff(t *testing.T) {
	doc := testDocument("DOC-1", "1.0", "active", "")
	task := testTask("TASK-1", "DOC-1")
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"
	taskReceipt := confirmedReceipt("TASK-1")
	taskReceipt.Confirmed = false
	taskReceipt.DocumentVersions = map[string]string{"DOC-1": "1.0"}

	report := Evaluate(testInputs(
		[]ScopeItem{task, doc},
		[]Receipt{taskReceipt, docReceipt},
		nil,
	), nil, testOptions())

	item := findItem(t, report, "TASK-1")
	if item.Status != StatusBlocked {
		t.Fatalf("status = %q, want %q", item.Status, StatusBlocked)
	}
	if !hasCode(item.Findings, CodeReceiptUnconfirmed) {
		t.Fatalf("findings = %+v, want %q", item.Findings, CodeReceiptUnconfirmed)
	}
	if report.CanProceed {
		t.Fatal("handoff must not proceed with an unconfirmed item")
	}
}

func TestMissingReceiptBlocksHandoff(t *testing.T) {
	doc := testDocument("DOC-1", "1.0", "active", "")
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"

	report := Evaluate(testInputs(
		[]ScopeItem{testTask("TASK-1", "DOC-1"), doc},
		[]Receipt{docReceipt},
		nil,
	), nil, testOptions())

	item := findItem(t, report, "TASK-1")
	if item.Status != StatusBlocked || !hasCode(item.Findings, CodeReceiptMissing) {
		t.Fatalf("item = %+v, want blocked with %q", item, CodeReceiptMissing)
	}
}

func TestDuplicateReceiptBlocksHandoff(t *testing.T) {
	doc := testDocument("DOC-1", "1.0", "active", "")
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"

	report := Evaluate(testInputs(
		[]ScopeItem{doc},
		[]Receipt{docReceipt, docReceipt},
		nil,
	), nil, testOptions())

	item := findItem(t, report, "DOC-1")
	if item.Status != StatusBlocked || !hasCode(item.Findings, CodeReceiptDuplicate) {
		t.Fatalf("item = %+v, want receipt_duplicate blocker", item)
	}
}

func TestTaskReceiptPinningExtraDocumentWarns(t *testing.T) {
	doc := testDocument("DOC-1", "1.0", "active", "")
	task := testTask("TASK-1", "DOC-1")
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"
	taskReceipt := confirmedReceipt("TASK-1")
	taskReceipt.DocumentVersions = map[string]string{
		"DOC-1": "1.0",
		"DOC-X": "9.9",
	}

	report := Evaluate(testInputs(
		[]ScopeItem{task, doc},
		[]Receipt{taskReceipt, docReceipt},
		nil,
	), nil, testOptions())

	item := findItem(t, report, "TASK-1")
	if item.Status != StatusReady {
		t.Fatalf("status = %q, want ready (scope mismatch is a warning)", item.Status)
	}
	if !hasCode(item.Findings, CodeReceiptScopeMismatch) {
		t.Fatalf("findings = %+v, want %q", item.Findings, CodeReceiptScopeMismatch)
	}
	if item.Complete {
		t.Fatal("scope mismatch warning must make the item incomplete")
	}
}

func TestPermissionDeniedBlocksDocumentAndTask(t *testing.T) {
	doc := testDocument("DOC-INTERNAL", "1.0", "active", "")
	doc.Access = Access{AllowedTeams: []string{"team-a"}}
	task := testTask("TASK-1", "DOC-INTERNAL")
	docReceipt := confirmedReceipt("DOC-INTERNAL")
	docReceipt.SignedVersion = "1.0"
	taskReceipt := confirmedReceipt("TASK-1")
	taskReceipt.DocumentVersions = map[string]string{"DOC-INTERNAL": "1.0"}

	report := Evaluate(testInputs(
		[]ScopeItem{task, doc},
		[]Receipt{taskReceipt, docReceipt},
		nil,
	), nil, testOptions())

	for _, id := range []string{"TASK-1", "DOC-INTERNAL"} {
		item := findItem(t, report, id)
		if item.Status != StatusBlocked || !hasCode(item.Findings, CodePermissionDenied) {
			t.Fatalf("%s = %+v, want permission_denied blocker", id, item)
		}
	}
}

func TestStaleVersionsBlockHandoff(t *testing.T) {
	doc := testDocument("DOC-1", "2.0", "active", "")
	task := testTask("TASK-1", "DOC-1")
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"
	taskReceipt := confirmedReceipt("TASK-1")
	taskReceipt.DocumentVersions = map[string]string{"DOC-1": "1.0"}

	report := Evaluate(testInputs(
		[]ScopeItem{task, doc},
		[]Receipt{taskReceipt, docReceipt},
		nil,
	), nil, testOptions())

	for _, id := range []string{"TASK-1", "DOC-1"} {
		item := findItem(t, report, id)
		if item.Status != StatusBlocked || !hasCode(item.Findings, CodeVersionStale) {
			t.Fatalf("%s = %+v, want version_stale blocker", id, item)
		}
	}
}

func TestLifecycleRetiredAndExpiredBlock(t *testing.T) {
	retired := testDocument("DOC-RETIRED", "1.0", "retired", "2027-01-01")
	expired := testDocument("DOC-EXPIRED", "1.0", "sunsetting", "2026-12-01")
	missing := testDocument("DOC-NO-LIFECYCLE", "1.0", "", "")
	missing.Lifecycle = nil
	noDate := testDocument("DOC-NO-DATE", "1.0", "deprecated", "")
	receipts := []Receipt{}
	for _, doc := range []ScopeItem{retired, expired, missing, noDate} {
		receipt := confirmedReceipt(doc.ID)
		receipt.SignedVersion = doc.Version
		receipts = append(receipts, receipt)
	}

	report := Evaluate(testInputs(
		[]ScopeItem{retired, expired, missing, noDate},
		receipts,
		nil,
	), nil, testOptions())

	cases := map[string]string{
		"DOC-RETIRED":      CodeLifecycleRetired,
		"DOC-EXPIRED":      CodeLifecycleExpired,
		"DOC-NO-LIFECYCLE": CodeLifecycleMissing,
		"DOC-NO-DATE":      CodeLifecycleDateMissing,
	}
	for id, code := range cases {
		item := findItem(t, report, id)
		if item.Status != StatusBlocked || !hasCode(item.Findings, code) {
			t.Fatalf("%s = %+v, want blocked with %q", id, item.Findings, code)
		}
	}
}

func replacement(status MaterialStatus, gap Gap) DocumentReplacement {
	return DocumentReplacement{
		Materials: []Material{{ID: "REPL-1", Status: status}},
		Gaps:      []Gap{gap},
	}
}

func TestPendingSupplementAllowedFarFromSunset(t *testing.T) {
	doc := testDocument("DOC-OLD", "1.0", "sunsetting", "2027-01-10")
	receipt := confirmedReceipt("DOC-OLD")
	receipt.SignedVersion = "1.0"
	repl := replacement(MaterialInProgress, Gap{
		ID: "GAP-1", Status: "open", Description: "runbook 未验证",
	})

	report := Evaluate(testInputs(
		[]ScopeItem{doc},
		[]Receipt{receipt},
		map[string]DocumentReplacement{"DOC-OLD": repl},
	), nil, testOptions())

	item := findItem(t, report, "DOC-OLD")
	if item.Status != StatusPendingSupplement {
		t.Fatalf("status = %q, want %q", item.Status, StatusPendingSupplement)
	}
	if !report.CanProceed {
		t.Fatal("pending supplement far from sunset should still allow the hand-off")
	}
	if report.Complete {
		t.Fatal("pending supplement must not be reported as complete")
	}
	if hasCode(item.Findings, CodeReplacementEscalated) {
		t.Fatal("replacement must not be escalated outside the window")
	}
}

func TestPendingSupplementEscalatesNearSunset(t *testing.T) {
	doc := testDocument("DOC-OLD", "1.0", "sunsetting", "2026-12-13")
	receipt := confirmedReceipt("DOC-OLD")
	receipt.SignedVersion = "1.0"
	repl := replacement(MaterialDraft, Gap{ID: "GAP-1", Status: "open"})

	report := Evaluate(testInputs(
		[]ScopeItem{doc},
		[]Receipt{receipt},
		map[string]DocumentReplacement{"DOC-OLD": repl},
	), nil, testOptions())

	item := findItem(t, report, "DOC-OLD")
	if item.Status != StatusEscalated {
		t.Fatalf("status = %q, want %q", item.Status, StatusEscalated)
	}
	if !hasCode(item.Findings, CodeReplacementEscalated) {
		t.Fatalf("findings = %+v, want %q", item.Findings, CodeReplacementEscalated)
	}
	if report.CanProceed {
		t.Fatal("escalated pending replacement must block the hand-off")
	}
}

func TestReplacementRequiredButMissingBlocks(t *testing.T) {
	doc := testDocument("DOC-OLD", "1.0", "sunsetting", "2027-01-10")
	receipt := confirmedReceipt("DOC-OLD")
	receipt.SignedVersion = "1.0"

	report := Evaluate(testInputs(
		[]ScopeItem{doc},
		[]Receipt{receipt},
		nil,
	), nil, testOptions())

	item := findItem(t, report, "DOC-OLD")
	if item.Status != StatusBlocked || !hasCode(item.Findings, CodeReplacementMissing) {
		t.Fatalf("item = %+v, want replacement_missing blocker", item)
	}
}

func TestBlockingReplacementGapBlocks(t *testing.T) {
	doc := testDocument("DOC-OLD", "1.0", "sunsetting", "2027-01-10")
	receipt := confirmedReceipt("DOC-OLD")
	receipt.SignedVersion = "1.0"
	repl := replacement(MaterialReady, Gap{
		ID: "GAP-1", Status: "open", Blocking: true, Description: "字段映射未完成",
	})

	report := Evaluate(testInputs(
		[]ScopeItem{doc},
		[]Receipt{receipt},
		map[string]DocumentReplacement{"DOC-OLD": repl},
	), nil, testOptions())

	item := findItem(t, report, "DOC-OLD")
	if item.Status != StatusBlocked || !hasCode(item.Findings, CodeReplacementGap) {
		t.Fatalf("item = %+v, want blocking gap blocker", item)
	}
}

type stubResolver map[string]Attachment

func (s stubResolver) Lookup(id string) (Attachment, bool) {
	attachment, ok := s[id]
	return attachment, ok
}

func TestMissingAttachmentTriggersMockWarning(t *testing.T) {
	doc := testDocument("DOC-1", "1.0", "active", "")
	task := testTask("TASK-1", "DOC-1")
	task.Attachments = []string{"ATT-KNOWN", "ATT-MISSING"}
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"
	taskReceipt := confirmedReceipt("TASK-1")
	taskReceipt.DocumentVersions = map[string]string{"DOC-1": "1.0"}

	report := Evaluate(testInputs(
		[]ScopeItem{task, doc},
		[]Receipt{taskReceipt, docReceipt},
		nil,
	), stubResolver{"ATT-KNOWN": {ID: "ATT-KNOWN", Ref: "mock://known"}}, testOptions())

	item := findItem(t, report, "TASK-1")
	if item.Status != StatusReady {
		t.Fatalf("status = %q, want ready (attachment issues are warnings)", item.Status)
	}
	if !hasCode(item.Findings, CodeAttachmentMissing) {
		t.Fatalf("findings = %+v, want %q", item.Findings, CodeAttachmentMissing)
	}
	if item.Complete {
		t.Fatal("missing attachment must make the item incomplete")
	}
	if !report.CanProceed {
		t.Fatal("missing attachment warning alone should not block the hand-off")
	}
}

func TestOrphanReceiptIsReported(t *testing.T) {
	doc := testDocument("DOC-1", "1.0", "active", "")
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"
	orphan := confirmedReceipt("TASK-GONE")

	report := Evaluate(testInputs(
		[]ScopeItem{doc},
		[]Receipt{docReceipt, orphan},
		nil,
	), nil, testOptions())

	if len(report.OrphanReceipts) != 1 || report.OrphanReceipts[0] != "TASK-GONE" {
		t.Fatalf("orphan receipts = %+v", report.OrphanReceipts)
	}
	if !hasCode(report.Warnings, CodeReceiptOrphan) {
		t.Fatalf("global warnings = %+v, want %q", report.Warnings, CodeReceiptOrphan)
	}
}

func TestOrphanReplacementRelationshipIsReported(t *testing.T) {
	doc := testDocument("DOC-1", "1.0", "active", "")
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"

	report := Evaluate(testInputs(
		[]ScopeItem{doc},
		[]Receipt{docReceipt},
		map[string]DocumentReplacement{
			"DOC-GONE": replacement(MaterialReady, Gap{ID: "GAP-1", Status: "closed"}),
		},
	), nil, testOptions())

	if len(report.OrphanReplacements) != 1 || report.OrphanReplacements[0] != "DOC-GONE" {
		t.Fatalf("orphan replacements = %+v", report.OrphanReplacements)
	}
	if !hasCode(report.Warnings, CodeReplacementOrphan) {
		t.Fatalf("global warnings = %+v, want %q", report.Warnings, CodeReplacementOrphan)
	}
}

func TestAllReadyHandoff(t *testing.T) {
	doc := testDocument("DOC-1", "1.0", "active", "")
	task := testTask("TASK-1", "DOC-1")
	docReceipt := confirmedReceipt("DOC-1")
	docReceipt.SignedVersion = "1.0"
	taskReceipt := confirmedReceipt("TASK-1")
	taskReceipt.DocumentVersions = map[string]string{"DOC-1": "1.0"}

	report := Evaluate(testInputs(
		[]ScopeItem{task, doc},
		[]Receipt{taskReceipt, docReceipt},
		nil,
	), nil, testOptions())

	if report.OverallStatus != StatusReady || !report.CanProceed || !report.Complete {
		t.Fatalf("report = %+v, want ready/complete", report)
	}
	for _, item := range report.Items {
		if item.Status != StatusReady || !item.Complete {
			t.Fatalf("item %s = %+v, want ready/complete", item.ID, item)
		}
	}
}
