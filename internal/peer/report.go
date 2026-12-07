package peer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"peerreview/internal/anchor"
	"peerreview/internal/domain"
)

type ReplyView struct {
	ID          string    `json:"id"`
	ParentID    string    `json:"parentId,omitempty"`
	AnonymousAs string    `json:"anonymousAs"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"createdAt"`
}

type FlagView struct {
	ID          string    `json:"id"`
	AnonymousAs string    `json:"anonymousAs"`
	Kind        string    `json:"kind"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ReviewView struct {
	ID                 string                `json:"id"`
	AssignmentID       string                `json:"assignmentId"`
	AnonymousAs        string                `json:"anonymousAs"`
	Anchor             domain.AnchorSnapshot `json:"anchor"`
	Body               string                `json:"body"`
	Score              int                   `json:"score"`
	Status             string                `json:"status"`
	LastCheckedVersion int                   `json:"lastCheckedVersion"`
	Expiry             *domain.ExpiryInfo    `json:"expiry,omitempty"`
	Replies            []ReplyView           `json:"replies,omitempty"`
	Flags              []FlagView            `json:"flags,omitempty"`
}

type AssignmentView struct {
	ID             string                  `json:"id"`
	AnonymousAs    string                  `json:"anonymousAs"`
	Status         string                  `json:"status"`
	CreatedVersion int                     `json:"createdVersion"`
	CurrentVersion int                     `json:"currentVersion"`
	Anchors        []domain.AnchorSnapshot `json:"anchors"`
	StaleAnchorIDs []string                `json:"staleAnchorIds,omitempty"`
}

type TransferView struct {
	ID                  string                  `json:"id"`
	Status              string                  `json:"status"`
	Reason              string                  `json:"reason,omitempty"`
	FromAnonymousAs     string                  `json:"fromAnonymousAs"`
	ToAnonymousAs       string                  `json:"toAnonymousAs"`
	ConfirmedVersion    int                     `json:"confirmedVersion"`
	CurrentVersion      int                     `json:"currentVersion"`
	Anchors             []domain.AnchorSnapshot `json:"anchors"`
	DroppedAnchorIDs    []string                `json:"droppedAnchorIds,omitempty"`
	ReanchoredAnchorIDs []string                `json:"reanchoredAnchorIds,omitempty"`
	DetachedReviewIDs   []string                `json:"detachedReviewIds,omitempty"`
	CreatedAt           time.Time               `json:"createdAt"`
}

type ScoreRecordView struct {
	ID               string   `json:"id"`
	AssignmentID     string   `json:"assignmentId"`
	AnonymousAs      string   `json:"anonymousAs"`
	WorkVersion      int      `json:"workVersion"`
	Revision         int      `json:"revision"`
	Score            float64  `json:"score"`
	CountedReviewIDs []string `json:"countedReviewIds"`
	ExpiredReviewIDs []string `json:"expiredReviewIds"`
	Counted          bool     `json:"counted"`
	Reason           string   `json:"reason"`
}

type Report struct {
	WorkID          string                  `json:"workId"`
	Title           string                  `json:"title"`
	CurrentVersion  int                     `json:"currentVersion"`
	Anonymized      bool                    `json:"anonymized"`
	AnchorChanges   []anchor.Change         `json:"anchorChanges"`
	Assignments     []AssignmentView        `json:"assignments"`
	Reviews         []ReviewView            `json:"reviews"`
	Score           ScoreSummary            `json:"score"`
	Transfers       []TransferView          `json:"transfers"`
	ExpiryDecisions []domain.ExpiryDecision `json:"expiryDecisions"`
	ScoreHistory    []ScoreRecordView       `json:"scoreHistory"`
	ExpiredRetained int                     `json:"expiredReviewsRetained"`
	GeneratedAt     time.Time               `json:"generatedAt"`
}

func (s *Service) Report(workID string) (*Report, error) {
	w, current, err := s.work(workID)
	if err != nil {
		return nil, err
	}
	report := &Report{
		WorkID:          w.ID,
		Title:           w.Title,
		CurrentVersion:  current.Version,
		Anonymized:      true,
		AnchorChanges:   []anchor.Change{},
		Assignments:     []AssignmentView{},
		Reviews:         []ReviewView{},
		Score:           s.Scores(workID),
		Transfers:       []TransferView{},
		ExpiryDecisions: []domain.ExpiryDecision{},
		ScoreHistory:    []ScoreRecordView{},
		GeneratedAt:     s.clock(),
	}
	if len(w.Revisions) >= 2 {
		prev := w.Revisions[len(w.Revisions)-2]
		report.AnchorChanges = anchor.Diff(prev, current)
	}
	for _, assignment := range s.state.Assignments {
		if assignment.WorkID != workID {
			continue
		}
		report.Assignments = append(report.Assignments, AssignmentView{
			ID: assignment.ID, AnonymousAs: assignment.AnonymousAs,
			Status:         string(assignment.Status),
			CreatedVersion: assignment.CreatedVersion, CurrentVersion: assignment.CurrentVersion,
			Anchors: assignment.Anchors, StaleAnchorIDs: assignment.StaleAnchorIDs,
		})
	}
	for _, review := range s.state.Reviews {
		if review.WorkID != workID {
			continue
		}
		if review.Status == domain.ReviewExpired {
			report.ExpiredRetained++
		}
		view := ReviewView{
			ID: review.ID, AssignmentID: review.AssignmentID,
			AnonymousAs: review.AnonymousAs, Anchor: review.Anchor,
			Body: review.Body, Score: review.Score, Status: string(review.Status),
			LastCheckedVersion: review.LastCheckedVersion, Expiry: review.Expiry,
		}
		for _, reply := range review.Replies {
			view.Replies = append(view.Replies, ReplyView{
				ID: reply.ID, ParentID: reply.ParentID,
				AnonymousAs: reply.AnonymousAs, Body: reply.Body, CreatedAt: reply.CreatedAt,
			})
		}
		for _, flag := range review.Flags {
			view.Flags = append(view.Flags, FlagView{
				ID: flag.ID, AnonymousAs: flag.AnonymousAs,
				Kind: flag.Kind, Note: flag.Note, CreatedAt: flag.CreatedAt,
			})
		}
		report.Reviews = append(report.Reviews, view)
	}
	for _, transfer := range s.state.Transfers {
		if transfer.WorkID != workID {
			continue
		}
		report.Transfers = append(report.Transfers, TransferView{
			ID: transfer.ID, Status: transfer.Status, Reason: transfer.Reason,
			FromAnonymousAs: transfer.FromAnonymousAs,
			ToAnonymousAs:   transfer.ToAnonymousAs, ConfirmedVersion: transfer.ConfirmedVersion,
			CurrentVersion: transfer.CurrentVersion,
			Anchors:        transfer.Anchors, DroppedAnchorIDs: transfer.DroppedAnchorIDs,
			ReanchoredAnchorIDs: transfer.ReanchoredAnchorIDs,
			DetachedReviewIDs:   transfer.DetachedReviewIDs, CreatedAt: transfer.CreatedAt,
		})
	}
	for _, decision := range s.state.ExpiryDecisions {
		if decision.WorkID == workID {
			report.ExpiryDecisions = append(report.ExpiryDecisions, decision)
		}
	}
	for _, record := range s.state.ScoreHistory {
		if record.WorkID != workID {
			continue
		}
		report.ScoreHistory = append(report.ScoreHistory, ScoreRecordView{
			ID: record.ID, AssignmentID: record.AssignmentID, AnonymousAs: record.AnonymousAs,
			WorkVersion: record.WorkVersion, Revision: record.Revision, Score: record.Score,
			CountedReviewIDs: record.CountedReviewIDs, ExpiredReviewIDs: record.ExpiredReviewIDs,
			Counted: record.Counted, Reason: record.Reason,
		})
	}
	return report, nil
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
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
