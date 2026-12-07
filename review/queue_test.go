package review

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestQueueUsesCategoryConfidenceAndBatchRules(t *testing.T) {
	dir := t.TempDir()
	if _, err := BuildMock(dir); err != nil {
		t.Fatalf("BuildMock: %v", err)
	}
	service := newTestService(t, dir)
	snapshot, err := service.BuildQueue()
	if err != nil {
		t.Fatalf("BuildQueue: %v", err)
	}
	if len(snapshot.Items) != 7 {
		t.Fatalf("initial queue length = %d, want 7", len(snapshot.Items))
	}
	if _, queued := queueItem(snapshot.Items, "CD-WELD-02"); queued {
		t.Fatalf("high-confidence standard-batch candidate should not be queued")
	}
	edge, ok := queueItem(snapshot.Items, "CD-EDGE-02")
	if !ok {
		t.Fatalf("urgent batch candidate missing from queue")
	}
	if !edge.BoundaryMock || edge.Category != "contamination" {
		t.Fatalf("boundary/urgent queue metadata wrong: %+v", edge)
	}
	boundary := findQueue(t, snapshot, "CD-EDGE-01")
	if !boundary.BoundaryMock || boundary.Reasons == nil {
		t.Fatalf("boundary mock candidate missing reasons: %+v", boundary)
	}
	if snapshot.RulesDigest == "" {
		t.Fatalf("rules digest missing")
	}
	data, err := os.ReadFile(filepath.Join(dir, queueFile))
	if err != nil {
		t.Fatalf("read queue.json: %v", err)
	}
	var persisted QueueSnapshot
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("decode queue.json: %v", err)
	}
	if len(persisted.Items) != len(snapshot.Items) {
		t.Fatalf("persisted queue items = %d", len(persisted.Items))
	}
}

func TestManualScrapChangesPriorityForSimilarDefects(t *testing.T) {
	dir := t.TempDir()
	if _, err := BuildMock(dir); err != nil {
		t.Fatalf("BuildMock: %v", err)
	}
	service := newTestService(t, dir)
	if _, err := service.RecordReview(ReviewInput{
		CandidateID: "CD-DENT-A1", Label: "dent", DefectDisposition: DispositionScrap,
		ImageVerdict: DispositionScrap, OperatorID: "op-scrap",
		OriginalBox: Rect{40, 50, 80, 20}, Note: "整图判废",
	}); err != nil {
		t.Fatalf("RecordReview: %v", err)
	}
	snapshot, err := service.BuildQueue()
	if err != nil {
		t.Fatalf("BuildQueue: %v", err)
	}
	itemA := findQueue(t, snapshot, "CD-DENT-A2")
	itemB := findQueue(t, snapshot, "CD-DENT-B2")
	if itemA.Category != itemB.Category || itemA.Confidence != itemB.Confidence {
		t.Fatalf("test pair is not visually comparable: A=%+v B=%+v", itemA, itemB)
	}
	if itemA.Priority == itemB.Priority {
		t.Fatalf("scrapped image priority was flattened: A=%.3f B=%.3f",
			itemA.Priority, itemB.Priority)
	}
	if itemA.Priority <= itemB.Priority {
		t.Fatalf("scrapped image should remain more urgent: A=%.3f B=%.3f",
			itemA.Priority, itemB.Priority)
	}
	if itemA.ManualVerdict != DispositionScrap || itemB.ManualVerdict != DispositionNone {
		t.Fatalf("manual verdict not represented: A=%s B=%s",
			itemA.ManualVerdict, itemB.ManualVerdict)
	}
	foundReason := false
	for _, reason := range itemA.Reasons {
		if reason == "image already manually scrapped" {
			foundReason = true
		}
	}
	if !foundReason {
		t.Fatalf("scrap reason missing: %+v", itemA.Reasons)
	}
	if _, queued := queueItem(snapshot.Items, "CD-DENT-A1"); queued {
		t.Fatalf("confirmed scrap candidate should leave the review queue")
	}
}
