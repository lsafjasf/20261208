package grader

import (
	"fmt"
	"slices"
	"time"
)

type MockDataset struct {
	GeneratedAt   time.Time      `json:"generated_at"`
	Profiles      []string       `json:"profiles"`
	ClassAnswers  []Answer       `json:"class_answers"`
	HiddenSamples []HiddenSample `json:"hidden_samples"`
}

type HiddenSampleArtifact struct {
	Schema      string           `json:"schema"`
	GeneratedAt time.Time        `json:"generated_at"`
	VersionID   string           `json:"version_id"`
	Gate        HiddenGateReport `json:"gate"`
}

type RollbackCheck struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
}

type RestoredManualRecord struct {
	AnswerID             string      `json:"answer_id"`
	Manual               ManualGrade `json:"manual"`
	FinalScore           float64     `json:"final_score"`
	MatchesSnapshot      bool        `json:"matches_snapshot"`
	MatchesVersionBundle bool        `json:"matches_version_bundle"`
}

type RestoredResult struct {
	AnswerID        string  `json:"answer_id"`
	RestoredScore   float64 `json:"restored_score"`
	RubricVersionID string  `json:"rubric_version_id"`
}

type RollbackBasis struct {
	Reason           string    `json:"reason"`
	SnapshotID       string    `json:"snapshot_id"`
	SnapshotFile     SavedFile `json:"snapshot_file"`
	TargetVersion    SavedFile `json:"target_version_file"`
	CurrentPointer   SavedFile `json:"current_pointer_file"`
	ActivatedVersion string    `json:"activated_version"`
}

type RollbackEvidence struct {
	Schema                string                 `json:"schema"`
	GeneratedAt           time.Time              `json:"generated_at"`
	FromVersion           string                 `json:"from_version"`
	ToVersion             string                 `json:"to_version"`
	RestoredRubric        Rubric                 `json:"restored_rubric"`
	RestoredResults       []RestoredResult       `json:"restored_results"`
	RestoredManualRecords []RestoredManualRecord `json:"restored_manual_records"`
	AllChecksPassed       bool                   `json:"all_checks_passed"`
	Checks                []RollbackCheck        `json:"checks"`
	Basis                 RollbackBasis          `json:"basis"`
}

func BuildRollbackEvidence(
	fromVersion VersionBundle,
	toVersion VersionBundle,
	snapshot ResultSnapshot,
	snapshotFile SavedFile,
	targetVersionFile SavedFile,
	currentPointer SavedFile,
) RollbackEvidence {
	evidence := RollbackEvidence{
		Schema:         "grading-rollback-evidence/v1",
		GeneratedAt:    time.Now().UTC(),
		FromVersion:    fromVersion.ID,
		ToVersion:      toVersion.ID,
		RestoredRubric: toVersion.Rubric,
		Basis: RollbackBasis{
			Reason:           "撤回新规则，恢复原阈值、原教师调整与覆盖前快照",
			SnapshotID:       snapshot.ID,
			SnapshotFile:     snapshotFile,
			TargetVersion:    targetVersionFile,
			CurrentPointer:   currentPointer,
			ActivatedVersion: toVersion.ID,
		},
	}

	adjustmentByAnswer := make(map[string]ManualGrade, len(toVersion.TeacherAdjustments))
	for _, adjustment := range toVersion.TeacherAdjustments {
		adjustmentByAnswer[adjustment.AnswerID] = adjustment.Manual
	}

	manualLookup := make(map[string]ManualGrade)
	for _, answerID := range sortedResultIDs(snapshot.Results) {
		result := snapshot.Results[answerID]
		evidence.RestoredResults = append(evidence.RestoredResults, RestoredResult{
			AnswerID:        result.AnswerID,
			RestoredScore:   result.Final(),
			RubricVersionID: result.RubricVersionID,
		})
		if result.Manual != nil {
			manualLookup[answerID] = *result.Manual
		}
	}

	manualsMatch := true
	for _, answerID := range sortedResultIDs(snapshot.Results) {
		result := snapshot.Results[answerID]
		if result.Manual == nil {
			continue
		}
		expected, inBundle := adjustmentByAnswer[answerID]
		bundleMatches := inBundle && expected == *result.Manual
		if !bundleMatches {
			manualsMatch = false
		}
		evidence.RestoredManualRecords = append(evidence.RestoredManualRecords, RestoredManualRecord{
			AnswerID:             answerID,
			Manual:               *result.Manual,
			FinalScore:           result.Final(),
			MatchesSnapshot:      result.Manual.Score == result.FinalScore,
			MatchesVersionBundle: bundleMatches,
		})
	}
	for answerID, manual := range adjustmentByAnswer {
		if _, exists := manualLookup[answerID]; !exists {
			manualsMatch = false
			evidence.RestoredManualRecords = append(evidence.RestoredManualRecords, RestoredManualRecord{
				AnswerID:             answerID,
				Manual:               manual,
				MatchesSnapshot:      false,
				MatchesVersionBundle: true,
			})
		}
	}

	evidence.Checks = []RollbackCheck{
		{
			Name:    "snapshot_version",
			Passed:  snapshot.VersionID == toVersion.ID,
			Message: fmt.Sprintf("snapshot was taken from %s, target is %s", snapshot.VersionID, toVersion.ID),
		},
		{
			Name:    "rubric_restored",
			Passed:  evidence.RestoredRubric.ID == toVersion.Rubric.ID,
			Message: fmt.Sprintf("restored rubric is %s", evidence.RestoredRubric.ID),
		},
		{
			Name:    "manual_records_restored",
			Passed:  manualsMatch,
			Message: "manual grades in the snapshot match the target version bundle",
		},
		{
			Name:    "results_restored",
			Passed:  len(snapshot.Results) > 0,
			Message: fmt.Sprintf("%d result(s) restored from snapshot", len(snapshot.Results)),
		},
	}
	evidence.AllChecksPassed = true
	for _, check := range evidence.Checks {
		if !check.Passed {
			evidence.AllChecksPassed = false
		}
	}
	return evidence
}

func sortedResultIDs(results map[string]Result) []string {
	ids := make([]string, 0, len(results))
	for id := range results {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
