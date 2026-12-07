package courseanchor

import (
	"fmt"
	"sort"
)

const (
	ReviewApproved             = "approved"
	ReviewRejected             = "rejected"
	ReviewReturnedForProofread = "returned_for_segment_proofreading"
)

type SegmentReview struct {
	SegmentID          string `json:"segment_id"`
	CandidateSegmentID string `json:"candidate_segment_id"`
	ConfirmedMeaning   bool   `json:"confirmed_meaning"`
	AnchorsChecked     bool   `json:"anchors_checked"`
	TermsChecked       bool   `json:"terms_checked"`
	Note               string `json:"note"`
	VerifiedPassed     bool   `json:"verified_passed"`
}

type Review struct {
	SchemaVersion         string          `json:"schema_version"`
	ID                    string          `json:"id"`
	CandidateID           string          `json:"candidate_id"`
	Reviewer              string          `json:"reviewer"`
	DecisionRequested     string          `json:"decision_requested"`
	Status                string          `json:"status"`
	ReviewedAt            string          `json:"reviewed_at"`
	RecordedAt            string          `json:"recorded_at"`
	Note                  string          `json:"note"`
	CourseLockSHA256      string          `json:"course_lock_sha256"`
	MachineSemanticStatus string          `json:"machine_semantic_status"`
	Fallback              string          `json:"fallback"`
	AnchorPassed          bool            `json:"anchor_passed"`
	Complete              bool            `json:"complete"`
	BlockingSegmentIDs    []string        `json:"blocking_segment_ids"`
	SegmentReviews        []SegmentReview `json:"segment_reviews"`
	VersionID             *string         `json:"version_id"`
}

type ReviewInput struct {
	ID             string
	CandidateID    string
	Reviewer       string
	Decision       string
	ReviewedAt     string
	RecordedAt     string
	Note           string
	SegmentReviews []SegmentReview
}

func BuildReview(course Course, candidate Candidate, report CandidateReport, input ReviewInput) (Review, error) {
	if input.ID == "" || input.CandidateID == "" || input.Reviewer == "" {
		return Review{}, fmt.Errorf("review id, candidate id and reviewer are required")
	}
	if input.Decision != ReviewApproved && input.Decision != ReviewRejected {
		return Review{}, fmt.Errorf("unsupported review decision %q", input.Decision)
	}
	if candidate.ID != input.CandidateID || report.CandidateID != input.CandidateID {
		return Review{}, fmt.Errorf("review candidate does not match candidate and report")
	}
	reportChecks := make(map[string]SegmentCheck, len(report.SegmentChecks))
	for _, check := range report.SegmentChecks {
		reportChecks[check.SourceSegmentID] = check
	}
	inputReviews := make(map[string]SegmentReview, len(input.SegmentReviews))
	for _, segmentReview := range input.SegmentReviews {
		inputReviews[segmentReview.SegmentID] = segmentReview
	}

	review := Review{
		SchemaVersion:         SchemaVersion,
		ID:                    input.ID,
		CandidateID:           input.CandidateID,
		Reviewer:              input.Reviewer,
		DecisionRequested:     input.Decision,
		ReviewedAt:            input.ReviewedAt,
		RecordedAt:            input.RecordedAt,
		Note:                  input.Note,
		CourseLockSHA256:      course.LockSHA256,
		MachineSemanticStatus: report.MachineSemanticStatus,
		Fallback:              report.Fallback,
		AnchorPassed:          report.Passed,
		BlockingSegmentIDs:    make([]string, 0),
	}

	mappingBySegment := make(map[string]Mapping, len(candidate.Mappings))
	for _, mapping := range candidate.Mappings {
		mappingBySegment[mapping.SourceSegmentID] = mapping
	}

	segmentOrder := make([]Segment, len(course.Segments))
	copy(segmentOrder, course.Segments)
	sort.Slice(segmentOrder, func(i, j int) bool { return segmentOrder[i].Order < segmentOrder[j].Order })

	for _, segment := range segmentOrder {
		machineCheck, machinePassed := reportChecks[segment.ID]
		sr, hasManual := inputReviews[segment.ID]
		if !hasManual {
			sr = SegmentReview{SegmentID: segment.ID, Note: "缺少该段人工校对记录"}
		}
		if sr.CandidateSegmentID == "" {
			sr.CandidateSegmentID = mappingBySegment[segment.ID].CandidateSegmentID
		}
		sr.VerifiedPassed = machinePassed && machineCheck.Passed && sr.AnchorsChecked && sr.TermsChecked

		blocked := !hasManual || !sr.VerifiedPassed || !sr.ConfirmedMeaning
		if machineCheck.Passed == false {
			blocked = true
		}
		if blocked {
			review.BlockingSegmentIDs = append(review.BlockingSegmentIDs, segment.ID)
		}
		review.SegmentReviews = append(review.SegmentReviews, sr)
	}

	if !review.AnchorPassed {
		for _, segment := range segmentOrder {
			if check, ok := reportChecks[segment.ID]; !ok || !check.Passed {
				if !containsString(review.BlockingSegmentIDs, segment.ID) {
					review.BlockingSegmentIDs = append(review.BlockingSegmentIDs, segment.ID)
				}
			}
		}
	}

	if input.Decision == ReviewRejected {
		review.Status = ReviewRejected
		review.Complete = false
	} else if len(review.BlockingSegmentIDs) == 0 {
		review.Status = ReviewApproved
		review.Complete = true
	} else {
		review.Status = ReviewReturnedForProofread
		review.Complete = false
	}
	return review, nil
}

func ValidateReviewForSave(course Course, candidate Candidate, report CandidateReport, review Review, versionID string) error {
	if review.Status != ReviewApproved || !review.Complete {
		return fmt.Errorf("review %q is not approved and complete", review.ID)
	}
	if review.DecisionRequested != ReviewApproved {
		return fmt.Errorf("review %q did not request approval", review.ID)
	}
	if review.CandidateID != candidate.ID || report.CandidateID != candidate.ID {
		return fmt.Errorf("review candidate does not match saved candidate")
	}
	if review.CourseLockSHA256 != course.LockSHA256 {
		return fmt.Errorf("review lock does not match locked course")
	}
	if !report.Passed || !review.AnchorPassed {
		return fmt.Errorf("anchor verification has not passed")
	}
	if !report.CourseIDMatch || !report.GlossaryFingerprintMatch {
		return fmt.Errorf("candidate is not bound to the locked course and unified glossary")
	}
	if report.MachineSemanticStatus != SemanticStatus || report.Fallback != FallbackReview ||
		review.MachineSemanticStatus != SemanticStatus || review.Fallback != FallbackReview {
		return fmt.Errorf("review did not preserve the manual semantic fallback")
	}
	if len(review.BlockingSegmentIDs) != 0 || len(review.SegmentReviews) != len(course.Segments) {
		return fmt.Errorf("manual segment proofreading is incomplete")
	}
	expectedSegments := make(map[string]struct{}, len(course.Segments))
	for _, segment := range course.Segments {
		expectedSegments[segment.ID] = struct{}{}
	}
	seenSegments := make(map[string]struct{}, len(review.SegmentReviews))
	for _, segmentReview := range review.SegmentReviews {
		if !segmentReview.ConfirmedMeaning || !segmentReview.AnchorsChecked ||
			!segmentReview.TermsChecked || !segmentReview.VerifiedPassed {
			return fmt.Errorf("segment %q has not passed manual proofreading", segmentReview.SegmentID)
		}
		if _, ok := expectedSegments[segmentReview.SegmentID]; !ok {
			return fmt.Errorf("review contains unknown segment %q", segmentReview.SegmentID)
		}
		if _, exists := seenSegments[segmentReview.SegmentID]; exists {
			return fmt.Errorf("review contains duplicate segment %q", segmentReview.SegmentID)
		}
		seenSegments[segmentReview.SegmentID] = struct{}{}
	}
	if len(seenSegments) != len(expectedSegments) {
		return fmt.Errorf("review does not cover every locked segment")
	}
	if review.VersionID != nil && versionID != "" && *review.VersionID != versionID {
		return fmt.Errorf("review already points to version %q", *review.VersionID)
	}
	return nil
}

func FindReview(reviews []Review, id string) (Review, bool) {
	for _, review := range reviews {
		if review.ID == id {
			return review, true
		}
	}
	return Review{}, false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
