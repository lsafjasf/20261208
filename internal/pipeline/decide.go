package pipeline

import (
	"fmt"
	"strings"
	"time"

	"nlqlineage/internal/model"
)

// DecisionInput 是一次人工选择的输入。
type DecisionInput struct {
	LineageID         string            `json:"lineage_id"`
	ChosenCandidateID string            `json:"chosen_candidate_id"`
	ChosenReason      string            `json:"chosen_reason"`
	RejectedReasons   map[string]string `json:"rejected_reasons"`
	DecidedBy         string            `json:"decided_by"`
}

// DecisionResult 返回发布结果；冲突时返回 ErrBlocked 且账本保留拦截记录。
type DecisionResult struct {
	Blocked *model.PublishBlocked `json:"blocked,omitempty"`
	Bundle  *model.Bundle         `json:"bundle,omitempty"`
}

// ErrBlocked 表示图内聚合与表格数值冲突，发布被拦截。
type ErrBlocked struct {
	CandidateID string
	Reasons     []string
}

func (e *ErrBlocked) Error() string {
	return fmt.Sprintf("候选 %s 因口径/数值冲突不得发布: %s",
		e.CandidateID, strings.Join(e.Reasons, "；"))
}

// Decide 记录人工选择。被选候选若冲突则拦截并留痕；通过则发布整组关联结果。
func (s *Service) Decide(in DecisionInput) (DecisionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ls, ok := s.state.Lineages[in.LineageID]
	if !ok {
		return DecisionResult{}, fmt.Errorf("血缘 %s 不存在", in.LineageID)
	}
	chosen, chosenReplay, err := s.findCandidate(ls, in.ChosenCandidateID)
	if err != nil {
		return DecisionResult{}, err
	}

	now := time.Now().UTC()
	if !chosenReplay.Reconcile.Publishable {
		blocked := model.PublishBlocked{
			CandidateID: chosen.ID,
			Reasons:     chosenReplay.Reconcile.Reasons,
			Conflicts:   chosenReplay.Reconcile.Conflicts,
			BlockedAt:   now,
		}
		if _, err := s.book.Append(model.EventPublishBlocked, in.LineageID,
			map[string]any{"blocked": blocked}); err != nil {
			return DecisionResult{}, err
		}
		if err := s.refresh(); err != nil {
			return DecisionResult{}, err
		}
		return DecisionResult{Blocked: &blocked},
			&ErrBlocked{CandidateID: chosen.ID, Reasons: blocked.Reasons}
	}

	selection := s.buildSelection(ls, chosen, in, now)
	bundle, err := s.buildBundle(ls, chosen, chosenReplay, selection, now)
	if err != nil {
		return DecisionResult{}, err
	}
	snapshot, err := s.book.SaveSnapshot(bundle.Coord.Version, bundle)
	if err != nil {
		return DecisionResult{}, err
	}
	bundle.SnapshotPath = snapshot

	if err := s.refresh(); err != nil {
		return DecisionResult{}, err
	}
	return DecisionResult{Bundle: &bundle}, nil
}

func (s *Service) findCandidate(ls *LineageState, id string) (model.Candidate, model.ReplayResult, error) {
	for _, cand := range ls.Request.Candidates {
		if cand.ID == id {
			for _, rr := range ls.Replays {
				if rr.CandidateID == id {
					return cand, rr, nil
				}
			}
		}
	}
	return model.Candidate{}, model.ReplayResult{}, fmt.Errorf("候选 %s 不存在或尚未回放", id)
}

func (s *Service) buildSelection(ls *LineageState, chosen model.Candidate,
	in DecisionInput, now time.Time) model.Selection {
	decidedBy := in.DecidedBy
	if decidedBy == "" {
		decidedBy = "manual"
	}
	sel := model.Selection{
		ChosenCandidateID: chosen.ID,
		ChosenReason:      in.ChosenReason,
		DecidedBy:         decidedBy,
		DecidedAt:         now,
	}
	for _, cand := range ls.Request.Candidates {
		if cand.ID == chosen.ID {
			continue
		}
		reason := in.RejectedReasons[cand.ID]
		if strings.TrimSpace(reason) == "" {
			reason = s.autoRejectReason(ls, cand)
		}
		sel.RejectedCandidates = append(sel.RejectedCandidates, model.RejectedChoice{
			CandidateID: cand.ID,
			Reason:      reason,
			DecidedAt:   now,
			Source:      rejectSource(in.RejectedReasons[cand.ID]),
		})
	}
	return sel
}

func (s *Service) autoRejectReason(ls *LineageState, cand model.Candidate) string {
	for _, rr := range ls.Replays {
		if rr.CandidateID != cand.ID {
			continue
		}
		if !rr.Reconcile.Publishable {
			return "自动保留：" + strings.Join(rr.Reconcile.Reasons, "；")
		}
		return "自动保留：人工选择了另一口径一致的候选，本候选未被采用（候选理由：" + cand.Rationale + "）"
	}
	return "自动保留：该候选未被采用"
}

func rejectSource(manualReason string) string {
	if strings.TrimSpace(manualReason) == "" {
		return "auto"
	}
	return "manual"
}
