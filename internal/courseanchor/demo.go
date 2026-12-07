package courseanchor

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	buildTime      = "2026-12-08T09:05:00+08:00"
	beginnerReview = "2026-12-08T09:30:00+08:00"
	standardReview = "2026-12-08T09:35:00+08:00"
	demoSaveTime   = "2026-12-08T09:35:00+08:00"
)

type Package struct {
	Course     Course
	Candidates CandidateSet
	Report     AnchorReport
	Reviews    []Review
	Version    Version
}

func BuildArtifacts(outDir string) (Course, CandidateSet, AnchorReport, error) {
	course := NewCourse()
	if err := ValidateCourse(course); err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}
	if err := WriteJSON(filepath.Join(outDir, "course.json"), course); err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}

	candidates, err := BuildCandidates(course, buildTime)
	if err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}
	if err := WriteJSON(filepath.Join(outDir, "candidates.json"), candidates); err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}

	report, err := VerifyCandidates(course, candidates, buildTime)
	if err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}
	if err := WriteJSON(filepath.Join(outDir, "anchor-report.json"), report); err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}
	if err := WriteText(filepath.Join(outDir, "comparison.md"), RenderMarkdown(course, candidates, report, nil)); err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}
	if err := WriteText(filepath.Join(outDir, "comparison.html"), RenderHTML(course, candidates, report, nil)); err != nil {
		return Course{}, CandidateSet{}, AnchorReport{}, err
	}
	return course, candidates, report, nil
}

func Demo(outDir string, reset bool) (Package, error) {
	if outDir == "" {
		outDir = filepath.Join("artifacts", "courseanchor")
	}
	if reset {
		if err := os.RemoveAll(outDir); err != nil {
			return Package{}, err
		}
	}
	course, candidates, report, err := BuildArtifacts(outDir)
	if err != nil {
		return Package{}, err
	}
	if !report.AllPassed {
		return Package{}, fmt.Errorf("anchor verification failed; refusing to offer candidates")
	}

	beginner, ok := FindCandidate(candidates, "cand-beginner")
	if !ok {
		return Package{}, fmt.Errorf("missing beginner candidate")
	}
	beginnerReport, ok := CandidateReportFor(report.Reports, beginner.ID)
	if !ok {
		return Package{}, fmt.Errorf("missing beginner report")
	}
	beginnerReviewInput := ReviewInput{
		ID:          "review-beginner-proofread-01",
		CandidateID: beginner.ID,
		Reviewer:    "课程编辑·周老师",
		Decision:    ReviewApproved,
		ReviewedAt:  beginnerReview,
		RecordedAt:  beginnerReview,
		Note:        "选择入门级候选前，发现一段语义等价无法由本地 mock 证明，退回逐段校对。",
		SegmentReviews: segmentReviewsFor(course, beginner, func(segmentID string) (bool, string) {
			if segmentID == "seg-os-root" {
				return false, "入门改写对 os.Root 目录边界的表述需要逐段再核对"
			}
			return true, "已对照原锚点检查"
		}),
	}
	beginnerDecision, err := BuildReview(course, beginner, beginnerReport, beginnerReviewInput)
	if err != nil {
		return Package{}, err
	}

	standard, ok := FindCandidate(candidates, "cand-standard")
	if !ok {
		return Package{}, fmt.Errorf("missing standard candidate")
	}
	standardReport, ok := CandidateReportFor(report.Reports, standard.ID)
	if !ok {
		return Package{}, fmt.Errorf("missing standard report")
	}
	standardReviewInput := ReviewInput{
		ID:          "review-standard-approved-01",
		CandidateID: standard.ID,
		Reviewer:    "教研负责人·林老师",
		Decision:    ReviewApproved,
		ReviewedAt:  standardReview,
		RecordedAt:  standardReview,
		Note:        "已逐段核对术语解释、数字、代码和引用锚点；选择标准级改写并保存版本。",
		SegmentReviews: segmentReviewsFor(course, standard, func(string) (bool, string) {
			return true, "人工确认含义与原事实一致"
		}),
	}
	standardDecision, err := BuildReview(course, standard, standardReport, standardReviewInput)
	if err != nil {
		return Package{}, err
	}

	version, err := SaveVersion(outDir, course, standard, standardReport, standardDecision, demoSaveTime)
	if err != nil {
		return Package{}, err
	}
	standardDecision.VersionID = version.Review.VersionID
	reviews := []Review{beginnerDecision, standardDecision}
	if err := WriteJSON(filepath.Join(outDir, "reviews.json"), reviews); err != nil {
		return Package{}, err
	}

	if err := WriteText(filepath.Join(outDir, "comparison.md"), RenderMarkdown(course, candidates, report, reviews)); err != nil {
		return Package{}, err
	}
	if err := WriteText(filepath.Join(outDir, "comparison.html"), RenderHTML(course, candidates, report, reviews)); err != nil {
		return Package{}, err
	}
	if err := WriteJSON(filepath.Join(outDir, "review-template-standard.json"), reviewTemplate(course, standard)); err != nil {
		return Package{}, err
	}
	return Package{
		Course:     course,
		Candidates: candidates,
		Report:     report,
		Reviews:    reviews,
		Version:    version,
	}, nil
}

func reviewTemplate(course Course, candidate Candidate) []SegmentReview {
	template := segmentReviewsFor(course, candidate, func(string) (bool, string) {
		return false, "请人工对照原版后逐项改为 true"
	})
	for i := range template {
		template[i].AnchorsChecked = false
		template[i].TermsChecked = false
	}
	return template
}

func segmentReviewsFor(course Course, candidate Candidate, decide func(string) (bool, string)) []SegmentReview {
	var out []SegmentReview
	for _, segment := range orderedSegments(course.Segments) {
		mapping, _ := mappingFor(candidate, segment.ID)
		confirmed, note := decide(segment.ID)
		out = append(out, SegmentReview{
			SegmentID:          segment.ID,
			CandidateSegmentID: mapping.CandidateSegmentID,
			ConfirmedMeaning:   confirmed,
			AnchorsChecked:     true,
			TermsChecked:       true,
			Note:               note,
		})
	}
	return out
}
