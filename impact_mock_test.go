package coursecover

import (
	"reflect"
	"strings"
	"testing"
)

func TestImpactSharedActivityFansOutToAllObjectivesAndEvidence(t *testing.T) {
	ds := loadSeedDataset(t)
	in, err := Impact(ds, fixedNow, "ACT-07", &RefChange{
		From: ParseKey("OBJ-05@v1"),
		To:   ParseKey("OBJ-05@v2"),
	})
	if err != nil {
		t.Fatalf("Impact: %v", err)
	}
	if !in.Shared || in.ReferenceCount != 2 {
		t.Fatalf("ACT-07 should be shared by 2 refs, got shared=%v count=%d", in.Shared, in.ReferenceCount)
	}
	if !in.HasEvidence || in.EvidenceCount != 2 || len(in.AssessmentIDs) != 1 || in.AssessmentIDs[0] != "ASM-07" {
		t.Errorf("shared evidence summary wrong: %+v", in)
	}

	byRef := map[string]RefImpact{}
	for _, ri := range in.RefImpacts {
		byRef[ri.Ref.String()] = ri
	}
	exact := byRef["OBJ-04@v2"]
	if exact.State != "exact" || exact.ObjectiveStatus == "" {
		t.Errorf("OBJ-04 ref should be exact with matrix status: %+v", exact)
	}
	stale := byRef["OBJ-05@v1"]
	if stale.State != "version-mismatch" || stale.ChangePreview == nil {
		t.Fatalf("OBJ-05 ref should be mismatch with preview: %+v", stale)
	}
	if !stale.ChangePreview.Fixed || stale.ChangePreview.AfterState != "exact" {
		t.Errorf("retarget preview should fix: %+v", stale.ChangePreview)
	}

	// The other co-referenced objective must be explicitly checked.
	foundOther := false
	for _, k := range in.OtherObjectives {
		if k.String() == "OBJ-04@v2" {
			foundOther = true
		}
	}
	if !foundOther {
		t.Errorf("other objectives checked = %v, want OBJ-04@v2", in.OtherObjectives)
	}
	cross := ""
	for _, c := range in.CrossCheck {
		cross += c + "\n"
	}
	if !strings.Contains(cross, "OBJ-04") || !strings.Contains(cross, "ASM-07") {
		t.Errorf("cross-check must mention the other objective and evidence: %s", cross)
	}
}

func TestImpactRejectsUnknownActivity(t *testing.T) {
	ds := loadSeedDataset(t)
	if _, err := Impact(ds, fixedNow, "ACT-NOPE", nil); err == nil {
		t.Fatal("expected error for unknown activity")
	}
}

func TestMockCandidatesAreDeterministicAndTargetCurrentKeys(t *testing.T) {
	ds := loadSeedDataset(t)
	first := GenerateCandidates(ds, fixedNow)
	second := GenerateCandidates(ds, fixedNow)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("mock candidates must be deterministic across calls")
	}
	if len(first) != 3 {
		t.Fatalf("expected 3 candidates (OBJ-02 x1, OBJ-05 x2), got %d: %+v", len(first), first)
	}
	ids := map[string]bool{}
	for _, c := range first {
		ids[c.ID] = true
		if c.Source != "local-mock" {
			t.Errorf("candidate %s source = %q", c.ID, c.Source)
		}
		obj, ok := ds.ObjectiveByID(c.ObjectiveID)
		if !ok {
			t.Errorf("candidate %s targets unknown objective %s", c.ID, c.ObjectiveID)
		}
		if c.ObjectiveVersion != obj.Version {
			t.Errorf("candidate %s targets %s but current version is %s", c.ID, c.ObjectiveKey(), obj.Version)
		}
		if len(c.SuggestedEvidence) == 0 {
			t.Errorf("candidate %s should carry suggested evidence template", c.ID)
		}
	}
	for _, want := range []string{"CAND-OBJ-02-1", "CAND-OBJ-05-1", "CAND-OBJ-05-2"} {
		if !ids[want] {
			t.Errorf("missing candidate %s; got %v", want, ids)
		}
	}
}
