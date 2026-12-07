package peer

import (
	"math"
	"slices"
	"strconv"

	"peerreview/internal/domain"
)

type AssignmentScore struct {
	AssignmentID     string   `json:"assignmentId"`
	AnonymousAs      string   `json:"anonymousAs"`
	Status           string   `json:"status"`
	WorkVersion      int      `json:"workVersion"`
	Score            float64  `json:"score"`
	CountedReviewIDs []string `json:"countedReviewIds"`
	ExpiredReviewIDs []string `json:"expiredReviewIds"`
	Counted          bool     `json:"counted"`
	Reason           string   `json:"reason"`
}

type ScoreSummary struct {
	WorkScore          float64           `json:"workScore"`
	CountedAssignments int               `json:"countedAssignments"`
	Assignments        []AssignmentScore `json:"assignments"`
}

// refreshScores appends one audit record per changed assignment. Each
// assignment contributes at most one live score; duplicate assignment calls
// return before this method runs.
func (s *Service) refreshScores(reason string) error {
	latest := latestScoreByAssignment(s.state.ScoreHistory)
	for i := range s.state.Assignments {
		assignment := &s.state.Assignments[i]
		reviews := s.state.ReviewsFor(assignment.ID)
		if len(reviews) == 0 {
			continue
		}
		countedIDs := make([]string, 0)
		expiredIDs := make([]string, 0)
		total := 0
		for _, review := range reviews {
			if review.Status == domain.ReviewExpired {
				expiredIDs = append(expiredIDs, review.ID)
				continue
			}
			countedIDs = append(countedIDs, review.ID)
			total += review.Score
		}
		slices.Sort(countedIDs)
		slices.Sort(expiredIDs)

		score := 0.0
		counted := len(countedIDs) > 0
		if counted {
			score = round2(float64(total) / float64(len(countedIDs)))
		}
		recordReason := reason
		switch {
		case assignment.Status != domain.AssignmentActive && len(countedIDs) > 0:
			recordReason = "assignment_" + string(assignment.Status)
		case len(countedIDs) == 0 && len(expiredIDs) > 0:
			recordReason = "all_reviews_expired"
		}

		prior := latest[assignment.ID]
		if prior != nil && prior.Counted == counted &&
			math.Abs(prior.Score-score) < 0.0001 &&
			slices.Equal(prior.CountedReviewIDs, countedIDs) &&
			slices.Equal(prior.ExpiredReviewIDs, expiredIDs) &&
			prior.WorkVersion == assignment.CurrentVersion {
			continue
		}
		revision := 1
		if prior != nil {
			revision = prior.Revision + 1
		}
		record := domain.ScoreRecord{
			ID:               shortID("S", assignment.ID, strconv.Itoa(revision)),
			AssignmentID:     assignment.ID,
			WorkID:           assignment.WorkID,
			ReviewerID:       assignment.ReviewerID,
			AnonymousAs:      assignment.AnonymousAs,
			WorkVersion:      assignment.CurrentVersion,
			Revision:         revision,
			Score:            score,
			CountedReviewIDs: countedIDs,
			ExpiredReviewIDs: expiredIDs,
			Counted:          counted,
			Reason:           recordReason,
			At:               s.clock(),
		}
		s.state.ScoreHistory = append(s.state.ScoreHistory, record)
		latest[assignment.ID] = &s.state.ScoreHistory[len(s.state.ScoreHistory)-1]
		s.record("score_recorded", record.ID)
	}
	return nil
}

func latestScoreByAssignment(records []domain.ScoreRecord) map[string]*domain.ScoreRecord {
	out := make(map[string]*domain.ScoreRecord)
	for i := range records {
		out[records[i].AssignmentID] = &records[i]
	}
	return out
}

func (s *Service) Scores(workID string) ScoreSummary {
	latest := latestScoreByAssignment(s.state.ScoreHistory)
	summary := ScoreSummary{Assignments: []AssignmentScore{}}
	total := 0.0
	for _, assignment := range s.state.Assignments {
		if assignment.WorkID != workID {
			continue
		}
		record := latest[assignment.ID]
		if record == nil {
			continue
		}
		item := AssignmentScore{
			AssignmentID:     assignment.ID,
			AnonymousAs:      assignment.AnonymousAs,
			Status:           string(assignment.Status),
			WorkVersion:      record.WorkVersion,
			Score:            record.Score,
			CountedReviewIDs: record.CountedReviewIDs,
			ExpiredReviewIDs: record.ExpiredReviewIDs,
			Counted:          record.Counted,
			Reason:           record.Reason,
		}
		summary.Assignments = append(summary.Assignments, item)
		if record.Counted {
			total += record.Score
			summary.CountedAssignments++
		}
	}
	if summary.CountedAssignments > 0 {
		summary.WorkScore = round2(total / float64(summary.CountedAssignments))
	}
	return summary
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
