package peer

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"peerreview/internal/domain"
)

func TestAnonymousLinksStayStableAndReportHidesReviewerIDs(t *testing.T) {
	svc := newTestService(t)
	first := mustAssign(t, svc, "reviewer-lin")
	second := mustAssign(t, svc, "reviewer-bao")
	again, _, err := svc.Assign("work-city-walk", "reviewer-lin", 1)
	if err != nil {
		t.Fatal(err)
	}
	if first.AnonymousAs != again.AnonymousAs {
		t.Fatalf("anonymous alias changed on duplicate assignment: %s -> %s",
			first.AnonymousAs, again.AnonymousAs)
	}
	if first.AnonymousAs == second.AnonymousAs {
		t.Fatalf("different reviewers shared alias %s", first.AnonymousAs)
	}
	mustReview(t, svc, first.ID, "p-intro", 5)

	report, err := svc.Report("work-city-walk")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, reviewer := range []string{"reviewer-lin", "reviewer-bao"} {
		if strings.Contains(string(data), reviewer) {
			t.Fatalf("anonymized report leaked %s", reviewer)
		}
	}

	raw, err := os.ReadFile(svc.Store().IdentityAnchorsPath())
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Links       []domain.AnonymousLink `json:"links"`
		Assignments []struct {
			AssignmentID string                  `json:"assignmentId"`
			ReviewerID   string                  `json:"reviewerId"`
			Status       string                  `json:"status"`
			Anchors      []domain.AnchorSnapshot `json:"anchors"`
		} `json:"assignments"`
		Claims []struct {
			LinkID      string `json:"linkId"`
			ReviewerID  string `json:"reviewerId"`
			AnonymousAs string `json:"anonymousAs"`
			AnchorID    string `json:"anchorId"`
			ContentHash string `json:"contentHash"`
			Status      string `json:"status"`
		} `json:"claims"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Links) != 2 || len(doc.Claims) != 1 {
		t.Fatalf("identity/anchor sidecar incomplete: links=%d claims=%d", len(doc.Links), len(doc.Claims))
	}
	if len(doc.Assignments) != 2 || len(doc.Assignments[0].Anchors) != 3 {
		t.Fatalf("assignment anchors not tied to anonymous identity: %+v", doc.Assignments)
	}
	claim := doc.Claims[0]
	if claim.ReviewerID != "reviewer-lin" || claim.AnchorID != "p-intro" ||
		claim.ContentHash == "" || claim.Status != "valid" {
		t.Fatalf("anonymous relationship and revision anchor not kept together: %+v", claim)
	}
}
