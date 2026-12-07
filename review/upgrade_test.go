package review

import (
	"reflect"
	"strings"
	"testing"
)

func TestModelUpgradeOnlyRejudgesUnconfirmedCandidates(t *testing.T) {
	dir := t.TempDir()
	if _, err := BuildMock(dir); err != nil {
		t.Fatalf("BuildMock: %v", err)
	}
	service := newTestService(t, dir)
	for _, input := range []ReviewInput{
		{CandidateID: "CD-WELD-01", Label: "scratch", DefectDisposition: DispositionRework,
			OperatorID: "op-w", OriginalBox: Rect{80, 90, 160, 24}},
		{CandidateID: "CD-EDGE-01", Label: "burr", DefectDisposition: DispositionRework,
			LabelSource: SourceBoundaryMock, OperatorID: "op-e", OriginalBox: Rect{0, 232, 8, 8}},
		{CandidateID: "CD-DENT-A1", Label: "dent", DefectDisposition: DispositionScrap,
			ImageVerdict: DispositionScrap, OperatorID: "op-d", OriginalBox: Rect{40, 50, 80, 20}},
	} {
		if _, err := service.RecordReview(input); err != nil {
			t.Fatalf("RecordReview %s: %v", input.CandidateID, err)
		}
	}
	before, err := service.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot before upgrade: %v", err)
	}
	beforeTraining, err := service.ExportTraining()
	if err != nil {
		t.Fatalf("ExportTraining before upgrade: %v", err)
	}
	if len(beforeTraining.Labels) != 3 {
		t.Fatalf("training labels before upgrade = %d", len(beforeTraining.Labels))
	}
	report, err := service.UpgradeModel("mock-model-v2")
	if err != nil {
		t.Fatalf("UpgradeModel: %v", err)
	}
	rejudged, skipped := 0, 0
	for _, action := range report.Actions {
		switch action.Action {
		case "rejudged":
			rejudged++
		case "skipped":
			skipped++
			if !strings.HasPrefix(action.Reason, "confirmed label from ") {
				t.Fatalf("unexpected skip reason: %+v", action)
			}
		default:
			t.Fatalf("unexpected upgrade action: %+v", action)
		}
	}
	if rejudged != 5 || skipped != 3 {
		t.Fatalf("upgrade actions rejudged=%d skipped=%d", rejudged, skipped)
	}
	after, err := service.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot after upgrade: %v", err)
	}
	for _, id := range []string{"CD-WELD-01", "CD-EDGE-01", "CD-DENT-A1"} {
		oldCandidate, okOld := before.CandidateByID(id)
		newCandidate, okNew := after.CandidateByID(id)
		if !okOld || !okNew {
			t.Fatalf("candidate %s missing", id)
		}
		if oldCandidate.Category != newCandidate.Category ||
			oldCandidate.Confidence != newCandidate.Confidence ||
			oldCandidate.ModelVersion != newCandidate.ModelVersion ||
			!reflect.DeepEqual(oldCandidate.History, newCandidate.History) {
			t.Fatalf("confirmed candidate %s was modified: before=%+v after=%+v",
				id, oldCandidate, newCandidate)
		}
	}
	pending, ok := after.CandidateByID("CD-DENT-B1")
	if !ok || pending.ModelVersion != "mock-model-v2" || len(pending.History) != 1 {
		t.Fatalf("pending candidate was not rejudged: %+v", pending)
	}
	afterTraining, err := service.ExportTraining()
	if err != nil {
		t.Fatalf("ExportTraining after upgrade: %v", err)
	}
	if !reflect.DeepEqual(beforeTraining.Labels, afterTraining.Labels) {
		t.Fatalf("upgrade changed exported confirmed labels:\nbefore=%+v\nafter=%+v",
			beforeTraining.Labels, afterTraining.Labels)
	}
}
