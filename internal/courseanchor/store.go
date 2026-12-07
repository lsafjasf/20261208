package courseanchor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Version struct {
	SchemaVersion    string          `json:"schema_version"`
	VersionID        string          `json:"version_id"`
	CourseID         string          `json:"course_id"`
	CandidateID      string          `json:"candidate_id"`
	ReadingLevelID   string          `json:"reading_level_id"`
	Reviewer         string          `json:"reviewer"`
	ReviewID         string          `json:"review_id"`
	SavedAt          string          `json:"saved_at"`
	ContentSHA256    string          `json:"content_sha256"`
	CourseLockSHA256 string          `json:"course_lock_sha256"`
	Course           Course          `json:"course"`
	Candidate        Candidate       `json:"candidate"`
	AnchorReport     CandidateReport `json:"anchor_report"`
	Review           Review          `json:"review"`
}

type Current struct {
	VersionID string `json:"version_id"`
	UpdatedAt string `json:"updated_at"`
}

func SaveVersion(outDir string, course Course, candidate Candidate, report CandidateReport, review Review, savedAt string) (Version, error) {
	if err := ValidateReviewForSave(course, candidate, report, review, ""); err != nil {
		return Version{}, err
	}
	contentHash, err := versionContentHash(course, candidate, review)
	if err != nil {
		return Version{}, err
	}
	timestamp, err := time.Parse(time.RFC3339, savedAt)
	if err != nil {
		return Version{}, fmt.Errorf("parse saved_at: %w", err)
	}
	versionID := fmt.Sprintf("ver-%s-%s-%s", timestamp.Format("20060102T150405"), candidate.ReadingLevel.ID, contentHash[:8])
	if err := ValidateReviewForSave(course, candidate, report, review, versionID); err != nil {
		return Version{}, err
	}

	savedReview := review
	savedReview.VersionID = &versionID
	version := Version{
		SchemaVersion:    SchemaVersion,
		VersionID:        versionID,
		CourseID:         course.CourseID,
		CandidateID:      candidate.ID,
		ReadingLevelID:   candidate.ReadingLevel.ID,
		Reviewer:         review.Reviewer,
		ReviewID:         review.ID,
		SavedAt:          savedAt,
		ContentSHA256:    contentHash,
		CourseLockSHA256: course.LockSHA256,
		Course:           course,
		Candidate:        candidate,
		AnchorReport:     report,
		Review:           savedReview,
	}

	versionPath := filepath.Join(outDir, "versions", versionID+".json")
	if err := WriteJSON(versionPath, version); err != nil {
		return Version{}, err
	}
	current := Current{VersionID: versionID, UpdatedAt: savedAt}
	if err := WriteJSON(filepath.Join(outDir, "current.json"), current); err != nil {
		return Version{}, err
	}
	return version, nil
}

func versionContentHash(course Course, candidate Candidate, review Review) (string, error) {
	content := struct {
		CourseLockSHA256 string          `json:"course_lock_sha256"`
		Candidate        Candidate       `json:"candidate"`
		SegmentReviews   []SegmentReview `json:"segment_reviews"`
	}{
		CourseLockSHA256: course.LockSHA256,
		Candidate:        candidate,
		SegmentReviews:   review.SegmentReviews,
	}
	return Fingerprint(content)
}

func WriteJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempPath, 0o644); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func WriteText(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if _, err := temp.WriteString(text); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempPath, 0o644); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func ReadJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func ReadCourse(path string) (Course, error) {
	var course Course
	if err := ReadJSON(path, &course); err != nil {
		return Course{}, err
	}
	if err := ValidateCourse(course); err != nil {
		return Course{}, err
	}
	return course, nil
}

func ReadCandidates(path string) (CandidateSet, error) {
	var set CandidateSet
	if err := ReadJSON(path, &set); err != nil {
		return CandidateSet{}, err
	}
	return set, nil
}

func ReadReports(path string) (AnchorReport, error) {
	var report AnchorReport
	if err := ReadJSON(path, &report); err != nil {
		return AnchorReport{}, err
	}
	return report, nil
}

func ReadReviews(path string) ([]Review, error) {
	var reviews []Review
	if err := ReadJSON(path, &reviews); err != nil {
		return nil, err
	}
	return reviews, nil
}

func CandidateReportFor(reports []CandidateReport, candidateID string) (CandidateReport, bool) {
	for _, report := range reports {
		if report.CandidateID == candidateID {
			return report, true
		}
	}
	return CandidateReport{}, false
}
