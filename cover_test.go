package coursecover

import (
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 12, 8, 1, 0, 0, 0, time.FixedZone("CST", 8*3600))

func loadSeedDataset(t *testing.T) *Dataset {
	t.Helper()
	store, err := Open("data")
	if err != nil {
		t.Fatalf("Open(data): %v", err)
	}
	return store.Dataset()
}

func statusByObjective(r *Report) map[string]ObjectiveCoverage {
	out := map[string]ObjectiveCoverage{}
	for _, row := range r.Objectives {
		out[row.Objective.String()] = row
	}
	return out
}

// The seed dataset reproduces the exact prompt scenario: objectives were
// revised to v2 while activities/assessments keep old identifiers.
func TestStrictReportClassifiesSeedScenario(t *testing.T) {
	ds := loadSeedDataset(t)
	r := BuildReport(ds, fixedNow, ModeStrict)

	rows := statusByObjective(r)
	cases := map[string]string{
		"OBJ-01@v2": StatusCovered,
		"OBJ-02@v2": StatusGap,           // only OBJ-02@v1 ref
		"OBJ-03@v2": StatusNeedsEvidence, // exact ACT-04 but ASM-04 has no evidence
		"OBJ-04@v2": StatusCovered,
		"OBJ-05@v2": StatusGap, // shared ACT-07 carries draft OBJ-05@v1
	}
	for key, want := range cases {
		row, ok := rows[key]
		if !ok {
			t.Fatalf("missing matrix row %s", key)
		}
		if row.RawStatus != want {
			t.Errorf("%s raw status = %q, want %q", key, row.RawStatus, want)
		}
	}

	if rows["OBJ-02@v2"].EffectiveStatus != StatusExempted || rows["OBJ-02@v2"].ExemptionIDs[0] != "EXM-001" {
		t.Errorf("OBJ-02 should be overlaid by EXM-001, got %+v", rows["OBJ-02@v2"])
	}

	missingKeys := map[string]bool{}
	for _, m := range r.Missing {
		missingKeys[m.Objective.String()] = true
	}
	for _, key := range []string{"OBJ-02@v2", "OBJ-03@v2", "OBJ-05@v2"} {
		if !missingKeys[key] {
			t.Errorf("expected %s in missing list", key)
		}
	}

	if len(r.Extra) != 1 || r.Extra[0].Ref.String() != "OBJ-06@v1" || r.Extra[0].ActivityID != "ACT-06" {
		t.Errorf("extra list = %+v, want single ACT-06->OBJ-06@v1", r.Extra)
	}

	conflictRefs := map[string]bool{}
	for _, c := range r.Conflicts {
		conflictRefs[c.ActivityID+"->"+c.Ref.String()] = true
	}
	for _, want := range []string{
		"ACT-02->OBJ-02@v1",
		"ACT-03->OBJ-03@v1",
		"ACT-07->OBJ-05@v1",
	} {
		if !conflictRefs[want] {
			t.Errorf("conflict %s not listed; got %v", want, conflictRefs)
		}
	}

	if r.Summary.RawCovered != 2 || r.Summary.NeedsEvidence != 1 || r.Summary.Gap != 2 {
		t.Errorf("summary = %+v", r.Summary)
	}
	if r.Gate.OK {
		t.Errorf("seed gate must be blocked: %+v", r.Gate)
	}
}

// The legacy ID-only matcher shows all five objectives covered — the
// false completeness the tool must expose.
func TestIDOnlyModeIsFalseComplete(t *testing.T) {
	ds := loadSeedDataset(t)
	naive := BuildReport(ds, fixedNow, ModeIDOnly)
	for _, row := range naive.Objectives {
		if row.RawStatus != StatusCovered {
			t.Errorf("id-only %s = %q, want covered (false complete)", row.Objective, row.RawStatus)
		}
	}

	cmp := Compare(ds, fixedNow)
	if cmp.FalseCompleteCount != 3 {
		t.Errorf("FalseCompleteCount = %d, want 3 (OBJ-02, OBJ-03, OBJ-05)", cmp.FalseCompleteCount)
	}
	falseRows := map[string]bool{}
	for _, row := range cmp.Rows {
		if row.FalseComplete {
			falseRows[row.Objective.String()] = true
		}
	}
	for _, key := range []string{"OBJ-02@v2", "OBJ-03@v2", "OBJ-05@v2"} {
		if !falseRows[key] {
			t.Errorf("expected false-complete row %s", key)
		}
	}
}

// Coverage with an exact match but no evidence must never pass.
func TestEvidenceGateBlocksMatchedActivityWithoutEvidence(t *testing.T) {
	ds := &Dataset{
		Objectives: []Objective{{ID: "O1", Version: "v1", Title: "目标一"}},
		Activities: []Activity{{
			ID: "A1", Version: "v1", Title: "活动一", Status: "active",
			ObjectiveRefs: []ObjectiveRef{{ObjectiveID: "O1", Version: "v1"}},
		}},
		Assessments: []Assessment{{ID: "ASM1", ActivityID: "A1", Status: "pending"}},
	}
	r := BuildReport(ds, fixedNow, ModeStrict)
	row := r.Objectives[0]
	if row.RawStatus != StatusNeedsEvidence {
		t.Fatalf("status = %q, want needs-evidence", row.RawStatus)
	}
	if r.Gate.OK || len(r.Gate.CoverageBlockers) != 1 {
		t.Fatalf("gate should block evidence gap: %+v", r.Gate)
	}

	ds.Assessments[0].Evidence = []Evidence{{Kind: "report", Location: "e.pdf"}}
	r2 := BuildReport(ds, fixedNow, ModeStrict)
	if r2.Objectives[0].RawStatus != StatusCovered || !r2.Gate.OK {
		t.Fatalf("with evidence expected covered+gate ok: %+v %+v", r2.Objectives[0], r2.Gate)
	}
}

// An exemption changes the gate decision but must not erase the raw gap
// from the missing/conflict lists.
func TestExemptionOverlaysGateButKeepsGap(t *testing.T) {
	ds := loadSeedDataset(t)
	r := BuildReport(ds, fixedNow, ModeStrict)
	beforeMissing := len(r.Missing)
	beforeConflicts := len(r.Conflicts)

	ds.Exemptions = append(ds.Exemptions, Exemption{
		ID: "EXM-T", ObjectiveID: "OBJ-05", ObjectiveVersion: "v2",
		Teacher: "测试教师", Reason: "测试豁免", CreatedAt: "2026-12-01T00:00:00+08:00",
	})
	r2 := BuildReport(ds, fixedNow, ModeStrict)
	rows := statusByObjective(r2)
	if rows["OBJ-05@v2"].EffectiveStatus != StatusExempted {
		t.Errorf("OBJ-05 effective = %q, want exempted", rows["OBJ-05@v2"].EffectiveStatus)
	}
	if len(r2.Missing) != beforeMissing || len(r2.Conflicts) != beforeConflicts {
		t.Errorf("exemption erased raw lists: missing %d->%d conflicts %d->%d",
			beforeMissing, len(r2.Missing), beforeConflicts, len(r2.Conflicts))
	}
	var obj05Missing *MissingItem
	for i := range r2.Missing {
		if r2.Missing[i].Objective.String() == "OBJ-05@v2" {
			obj05Missing = &r2.Missing[i]
		}
	}
	if obj05Missing == nil || obj05Missing.ExemptionID != "EXM-T" {
		t.Errorf("OBJ-05 missing item should carry exemption id: %+v", obj05Missing)
	}
	// ACT-07 conflict on OBJ-05 is acknowledged by the blank-scope exemption.
	for _, c := range r2.Conflicts {
		if c.ActivityID == "ACT-07" && c.Ref.String() == "OBJ-05@v1" && c.ExemptionID != "EXM-T" {
			t.Errorf("ACT-07 conflict should be acknowledged by EXM-T: %+v", c)
		}
	}
}

// Expired exemptions do not apply.
func TestExpiredExemptionIgnored(t *testing.T) {
	ds := &Dataset{
		Objectives: []Objective{{ID: "O1", Version: "v2", Title: "目标一"}},
		Activities: []Activity{{
			ID: "A1", Version: "v1", Status: "active",
			ObjectiveRefs: []ObjectiveRef{{ObjectiveID: "O1", Version: "v1"}},
		}},
		Exemptions: []Exemption{{
			ID: "EXM-OLD", ObjectiveID: "O1", ObjectiveVersion: "v2",
			Teacher: "师", Reason: "过期", CreatedAt: "2025-01-01T00:00:00+08:00",
			ExpiresAt: "2026-01-01",
		}},
	}
	r := BuildReport(ds, fixedNow, ModeStrict)
	if r.Objectives[0].EffectiveStatus != StatusGap {
		t.Errorf("expired exemption must not apply, got %q", r.Objectives[0].EffectiveStatus)
	}
	if r.Gate.OK {
		t.Errorf("gate must block after expired exemption")
	}
}
