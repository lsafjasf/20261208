package archive_test

import (
	"errors"
	"reflect"
	"testing"

	"archiveentity/internal/archive"
	"archiveentity/internal/model"
)

func TestMergeExpandsSourcesAndRestoreRecoversTimelines(t *testing.T) {
	svc, _ := newService(t)
	replayMock(t, svc)
	st := loadState(t, svc)
	parentA, parentB := "ent-r-liwei-1912-teacher", "ent-r-liwei-1914-roster"
	beforeA := expand(t, st, parentA).Timeline
	beforeB := expand(t, st, parentB).Timeline

	ev := archive.EvidenceInput{
		Basis: []string{"同校同职务，时间连续，仍需人工复核"},
		Citations: []string{
			"record:r-liwei-1912-teacher",
			"record:r-liwei-1914-roster",
		},
	}
	child, err := svc.Merge([]string{parentA, parentB}, "李伟（待考合并）", "ent-liwei-merged", ev)
	if err != nil {
		t.Fatal(err)
	}
	if child.ID != "ent-liwei-merged" || child.Status != model.StatusActive {
		t.Fatalf("child=%+v", child)
	}
	st = loadState(t, svc)
	view := expand(t, st, child.ID)
	if len(view.Members) != 2 || len(view.Timeline) != 2 {
		t.Fatalf("merged expansion members=%d timeline=%d", len(view.Members), len(view.Timeline))
	}
	names := []string{view.Members[0].Name, view.Members[1].Name}
	if names[0] != "李伟" || names[1] != "李 伟" {
		t.Fatalf("original names not retained: %v", names)
	}
	if view.Members[0].Source.Citation == "" || view.Members[1].Source.Citation == "" {
		t.Fatal("merged members must expand their sources")
	}
	for _, id := range []string{parentA, parentB} {
		e, _ := st.EntityByID(id)
		if e.Status != model.StatusMerged || e.MergedInto != child.ID {
			t.Fatalf("parent %s status=%s mergedInto=%s", id, e.Status, e.MergedInto)
		}
	}
	if err := model.VerifyState(st); err != nil {
		t.Fatalf("revision chain: %v", err)
	}

	restore := archive.EvidenceInput{
		Basis: []string{"撤销待考合并，恢复独立时间线"},
		Citations: []string{
			"record:r-liwei-1912-teacher",
			"record:r-liwei-1914-roster",
		},
	}
	restored, err := svc.SplitRestore("ent-liwei-merged", restore)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored) != 2 {
		t.Fatalf("restored=%d", len(restored))
	}
	st = loadState(t, svc)
	if afterA := expand(t, st, parentA).Timeline; !reflect.DeepEqual(beforeA, afterA) {
		t.Fatalf("parent A timeline changed:\nbefore=%+v\nafter=%+v", beforeA, afterA)
	}
	if afterB := expand(t, st, parentB).Timeline; !reflect.DeepEqual(beforeB, afterB) {
		t.Fatalf("parent B timeline changed:\nbefore=%+v\nafter=%+v", beforeB, afterB)
	}
	splitNode, _ := st.EntityByID("ent-liwei-merged")
	if splitNode.Status != model.StatusSplit {
		t.Fatalf("merged node status=%s want split", splitNode.Status)
	}
	if len(expand(t, st, "ent-liwei-merged").Members) != 2 {
		t.Fatal("historical merged node should remain expandable after split")
	}
}

func TestMergeRequiresTraceableEvidenceAndLeavesNoFact(t *testing.T) {
	svc, _ := newService(t)
	replayMock(t, svc)
	st := loadState(t, svc)
	beforeRevisions, beforeEntities, beforeAccess := len(st.Revisions), len(st.Entities), len(st.Access)
	parents := []string{"ent-r-liwei-1912-teacher", "ent-r-liwei-1914-roster"}

	cases := []archive.EvidenceInput{
		{Basis: []string{"reason"}, Citations: []string{"record:does-not-exist"}},
		{Basis: nil, Citations: []string{"record:r-liwei-1912-teacher"}},
		{Basis: []string{"reason"}, Citations: []string{"entity:ent-r-liwei-1912-teacher"}},
		{Basis: []string{"only one parent cited"}, Citations: []string{"record:r-liwei-1912-teacher"}},
	}
	for _, ev := range cases {
		_, err := svc.Merge(parents, "should not exist", "ent-should-not-exist", ev)
		if !errors.Is(err, archive.ErrEvidence) {
			t.Fatalf("evidence error=%v input=%+v", err, ev)
		}
	}
	st = loadState(t, svc)
	if len(st.Revisions) != beforeRevisions || len(st.Entities) != beforeEntities || len(st.Access) != beforeAccess {
		t.Fatalf("failed merge left provenance/facts behind: rev %d->%d entities %d->%d access %d->%d",
			beforeRevisions, len(st.Revisions), beforeEntities, len(st.Entities), beforeAccess, len(st.Access))
	}
}

func TestSplitExtractUsesExactRecordsAndPreventsUnsafeRestore(t *testing.T) {
	svc, _ := newService(t)
	replayMock(t, svc)
	ev := archive.EvidenceInput{
		Basis: []string{"merge for split test"},
		Citations: []string{
			"record:r-liwei-1912-teacher",
			"record:r-liwei-1914-roster",
		},
	}
	_, err := svc.Merge(
		[]string{"ent-r-liwei-1912-teacher", "ent-r-liwei-1914-roster"},
		"merged", "ent-liwei-merged", ev,
	)
	if err != nil {
		t.Fatal(err)
	}
	splitEv := archive.EvidenceInput{
		Basis:     []string{"move the 1914 roster observation to a separate candidate"},
		Citations: []string{"record:r-liwei-1912-teacher"},
	}
	child, err := svc.SplitExtract("ent-liwei-merged", []string{"r-liwei-1914-roster"}, "1914 roster candidate", "ent-1914-only", splitEv)
	if err != nil {
		t.Fatal(err)
	}
	if child.ID != "ent-1914-only" {
		t.Fatalf("child=%s", child.ID)
	}
	st := loadState(t, svc)
	merged := expand(t, st, "ent-liwei-merged")
	if len(merged.Timeline) != 1 || merged.Timeline[0].RecordID != "r-liwei-1912-teacher" {
		t.Fatalf("remaining timeline=%+v", merged.Timeline)
	}
	extracted := expand(t, st, child.ID)
	if len(extracted.Timeline) != 1 || extracted.Timeline[0].RecordID != "r-liwei-1914-roster" {
		t.Fatalf("extracted timeline=%+v", extracted.Timeline)
	}
	_, err = svc.SplitRestore("ent-liwei-merged", ev)
	if !errors.Is(err, archive.ErrConflict) {
		t.Fatalf("restore after extraction should be refused, got %v", err)
	}
}
