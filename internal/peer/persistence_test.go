package peer

import (
	"encoding/json"
	"os"
	"testing"

	"peerreview/internal/domain"
)

func TestJSONEvidenceSurvivesReload(t *testing.T) {
	svc := newTestService(t)
	source := mustAssign(t, svc, "reviewer-lin")
	mustReview(t, svc, source.ID, "p-intro", 5)
	mustReview(t, svc, source.ID, "p-analysis", 3)
	mustReview(t, svc, source.ID, "p-conclusion", 4)
	mustRevisionV2(t, svc)
	transfer, target, err := svc.Transfer(source.ID, "reviewer-wu", 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	mustReview(t, svc, target.ID, "p-intro", 4)

	var transfers struct {
		Transfers []domain.Transfer `json:"transfers"`
	}
	readJSON(t, svc.Store().TransferAnchorsPath(), &transfers)
	if len(transfers.Transfers) != 1 || transfers.Transfers[0].ID != transfer.ID ||
		transfers.Transfers[0].Status != "confirmed" ||
		transfers.Transfers[0].ConfirmedVersion != 2 ||
		transfers.Transfers[0].CurrentVersion != 2 {
		t.Fatalf("transfer anchor file mismatch: %+v", transfers.Transfers)
	}
	for _, anchor := range transfers.Transfers[0].Anchors {
		if anchor.ContentHash == "" || anchor.Version != 2 {
			t.Fatalf("transfer anchor missing version/hash: %+v", anchor)
		}
	}

	var expiry struct {
		Decisions []domain.ExpiryDecision `json:"decisions"`
	}
	readJSON(t, svc.Store().ExpiryDecisionsPath(), &expiry)
	if len(expiry.Decisions) < 2 {
		t.Fatalf("expiry decisions not persisted: %+v", expiry.Decisions)
	}
	reasons := map[string]bool{}
	for _, d := range expiry.Decisions {
		reasons[d.Reason] = true
	}
	if !reasons["content_changed"] || !reasons["paragraph_removed"] {
		t.Fatalf("expiry reasons missing: %v", reasons)
	}

	var history struct {
		Records []domain.ScoreRecord `json:"records"`
	}
	readJSON(t, svc.Store().ScoreHistoryPath(), &history)
	if len(history.Records) == 0 {
		t.Fatal("score history is empty")
	}
	var transferredSeen, countedSeen bool
	for _, record := range history.Records {
		if record.AssignmentID == source.ID && record.Counted &&
			len(record.ExpiredReviewIDs) == 2 && len(record.CountedReviewIDs) == 1 {
			transferredSeen = true
		}
		if record.AssignmentID == target.ID && record.Counted && record.Revision == 1 {
			countedSeen = true
		}
	}
	if !transferredSeen || !countedSeen {
		t.Fatalf("score history does not retain expired/valid split: %+v", history.Records)
	}

	var identity struct {
		Links       []domain.AnonymousLink `json:"links"`
		Assignments []map[string]any       `json:"assignments"`
		Claims      []map[string]any       `json:"claims"`
	}
	readJSON(t, svc.Store().IdentityAnchorsPath(), &identity)
	if len(identity.Links) != 2 || len(identity.Assignments) != 2 || len(identity.Claims) != 4 {
		t.Fatalf("identity/anchor file incomplete: links=%d assignments=%d claims=%d",
			len(identity.Links), len(identity.Assignments), len(identity.Claims))
	}

	reloaded := New(svc.Store(), testClock(svc.clock()))
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(reloaded.State().Reviews) != len(svc.State().Reviews) ||
		len(reloaded.State().Transfers) != len(svc.State().Transfers) {
		t.Fatalf("reload lost records")
	}
	if got, want := reloaded.Scores("work-city-walk"), svc.Scores("work-city-walk"); got.WorkScore != want.WorkScore ||
		got.CountedAssignments != want.CountedAssignments {
		t.Fatalf("reload changed score: got=%+v want=%+v", got, want)
	}
}

func readJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}
