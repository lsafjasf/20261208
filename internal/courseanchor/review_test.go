package courseanchor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIncompleteManualProofreadingBlocksApproval(t *testing.T) {
	course, set, report := testPackage(t)
	beginner := mustCandidate(t, set, "cand-beginner")
	beginnerReport := mustCandidateReport(t, report, "cand-beginner")
	review, err := BuildReview(course, beginner, beginnerReport, ReviewInput{
		ID:          "review-blocked",
		CandidateID: beginner.ID,
		Reviewer:    "课程编辑",
		Decision:    ReviewApproved,
		ReviewedAt:  beginnerReview,
		RecordedAt:  beginnerReview,
		SegmentReviews: segmentReviewsFor(course, beginner, func(segmentID string) (bool, string) {
			if segmentID == "seg-os-root" {
				return false, "目录边界语义无法由本地 mock 证明"
			}
			return true, "已检查"
		}),
	})
	if err != nil {
		t.Fatalf("build review: %v", err)
	}
	if review.Status != ReviewReturnedForProofread {
		t.Fatalf("status = %q", review.Status)
	}
	if review.Complete {
		t.Fatal("incomplete review must not be complete")
	}
	if len(review.BlockingSegmentIDs) != 1 || review.BlockingSegmentIDs[0] != "seg-os-root" {
		t.Fatalf("blocking segments = %v", review.BlockingSegmentIDs)
	}

	outDir := t.TempDir()
	if _, err := SaveVersion(outDir, course, beginner, beginnerReport, review, demoSaveTime); err == nil {
		t.Fatal("expected save to be rejected")
	}
}

func TestApprovedVersionPersistsFullMappingAndCurrentPointer(t *testing.T) {
	course, set, report := testPackage(t)
	standard := mustCandidate(t, set, "cand-standard")
	standardReport := mustCandidateReport(t, report, "cand-standard")
	review, err := BuildReview(course, standard, standardReport, ReviewInput{
		ID:          "review-approved",
		CandidateID: standard.ID,
		Reviewer:    "教研负责人",
		Decision:    ReviewApproved,
		ReviewedAt:  standardReview,
		RecordedAt:  standardReview,
		SegmentReviews: segmentReviewsFor(course, standard, func(string) (bool, string) {
			return true, "人工确认含义与原事实一致"
		}),
	})
	if err != nil {
		t.Fatalf("build review: %v", err)
	}
	if review.Status != ReviewApproved || !review.Complete || len(review.BlockingSegmentIDs) != 0 {
		t.Fatalf("unexpected review: %+v", review)
	}
	if review.MachineSemanticStatus != SemanticStatus || review.Fallback != FallbackReview {
		t.Fatalf("semantic gate not recorded: %+v", review)
	}

	outDir := t.TempDir()
	version, err := SaveVersion(outDir, course, standard, standardReport, review, demoSaveTime)
	if err != nil {
		t.Fatalf("save version: %v", err)
	}
	if version.CourseLockSHA256 != course.LockSHA256 {
		t.Fatal("version lost the course lock")
	}
	if version.CandidateID != standard.ID || len(version.Candidate.Mappings) != len(course.Segments) {
		t.Fatal("version lost the original-to-candidate mapping")
	}
	if version.Review.VersionID == nil || *version.Review.VersionID != version.VersionID {
		t.Fatal("saved review does not point at the version")
	}
	if version.ContentSHA256 == "" {
		t.Fatal("missing content hash")
	}

	versionPath := filepath.Join(outDir, "versions", version.VersionID+".json")
	if _, err := os.Stat(versionPath); err != nil {
		t.Fatalf("version file: %v", err)
	}
	var loadedVersion Version
	if err := ReadJSON(versionPath, &loadedVersion); err != nil {
		t.Fatalf("read version: %v", err)
	}
	if loadedVersion.Review.Reviewer != "教研负责人" || loadedVersion.ContentSHA256 != version.ContentSHA256 {
		t.Fatal("version file does not round-trip")
	}
	var current Current
	if err := ReadJSON(filepath.Join(outDir, "current.json"), &current); err != nil {
		t.Fatalf("read current: %v", err)
	}
	if current.VersionID != version.VersionID {
		t.Fatalf("current pointer = %q", current.VersionID)
	}
}

func TestSaveValidationRejectsTamperedReviews(t *testing.T) {
	course, set, report := testPackage(t)
	standard := mustCandidate(t, set, "cand-standard")
	standardReport := mustCandidateReport(t, report, "cand-standard")
	review, err := BuildReview(course, standard, standardReport, ReviewInput{
		ID:          "review-tamper",
		CandidateID: standard.ID,
		Reviewer:    "教研负责人",
		Decision:    ReviewApproved,
		ReviewedAt:  standardReview,
		RecordedAt:  standardReview,
		SegmentReviews: segmentReviewsFor(course, standard, func(string) (bool, string) {
			return true, "人工确认"
		}),
	})
	if err != nil {
		t.Fatalf("build review: %v", err)
	}

	tampered := review
	tampered.SegmentReviews = append([]SegmentReview(nil), review.SegmentReviews...)
	tampered.SegmentReviews[0].ConfirmedMeaning = false
	if err := ValidateReviewForSave(course, standard, standardReport, tampered, ""); err == nil {
		t.Fatal("unconfirmed meaning should block save")
	}

	tampered = review
	tampered.BlockingSegmentIDs = []string{"seg-release"}
	if err := ValidateReviewForSave(course, standard, standardReport, tampered, ""); err == nil {
		t.Fatal("blocking segment should block save")
	}

	tampered = review
	tampered.SegmentReviews = append(tampered.SegmentReviews, tampered.SegmentReviews[0])
	if err := ValidateReviewForSave(course, standard, standardReport, tampered, ""); err == nil {
		t.Fatal("duplicate segment review should block save")
	}

	tampered = review
	tampered.MachineSemanticStatus = "proven"
	if err := ValidateReviewForSave(course, standard, standardReport, tampered, ""); err == nil {
		t.Fatal("tampered semantic status should block save")
	}
}
