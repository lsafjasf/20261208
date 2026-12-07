package ledger

import (
	"fmt"
	"strings"
	"time"

	"decisionledger/internal/domain"
)

// WithdrawProposal 同步检查提案任务及其全部下游依赖。
// 直接任务进入 review_required，下游任务进入 blocked；已完成任务标为 stale_completed。
func (l *Ledger) WithdrawProposal(proposalID, actor, reason string) (*domain.WithdrawalResult, error) {
	proposal, err := l.proposal(proposalID)
	if err != nil {
		return nil, err
	}
	if !nonEmpty(actor, reason) {
		return nil, fmt.Errorf("撤回提案必须提供操作人与原因")
	}
	directIDs := l.directTaskIDs(proposalID)
	downstreamIDs := l.downstreamTaskIDs(directIDs)
	result := &domain.WithdrawalResult{
		ProposalID:        proposalID,
		AffectedTaskIDs:   mergeIDs(directIDs, downstreamIDs),
		DirectTaskIDs:     directIDs,
		DownstreamTaskIDs: downstreamIDs,
		AlreadyWithdrawn:  proposal.Status == domain.ProposalWithdrawn,
	}
	if result.AlreadyWithdrawn {
		return result, nil
	}

	now := l.now()
	for _, taskID := range directIDs {
		task, err := l.task(taskID)
		if err != nil {
			return nil, err
		}
		change := l.applyTaskChange(task, proposalID, false, reason, now)
		if change != nil {
			result.Changes = append(result.Changes, *change)
		}
	}
	for _, taskID := range downstreamIDs {
		task, err := l.task(taskID)
		if err != nil {
			return nil, err
		}
		change := l.applyTaskChange(task, proposalID, true, reason, now)
		if change != nil {
			result.Changes = append(result.Changes, *change)
		}
	}
	proposal.Status = domain.ProposalWithdrawn
	proposal.WithdrawnBy = strings.TrimSpace(actor)
	proposal.WithdrawReason = strings.TrimSpace(reason)
	proposal.WithdrawnAt = now
	return result, nil
}

func (l *Ledger) applyTaskChange(task *domain.Task, proposalID string, downstream bool, reason string, now time.Time) *domain.ActionChange {
	from := task.Status
	to := nextTaskStatus(from, downstream)
	if to == "" {
		return nil
	}
	kind := domain.ActionProposalWithdrawn
	if downstream {
		kind = domain.ActionDownstreamCheck
	}
	change := domain.ActionChange{
		ID:         fmt.Sprintf("CHG-%d-%s", len(l.state.ActionChanges)+1, task.ID),
		ProposalID: proposalID,
		TaskID:     task.ID,
		Kind:       kind,
		FromStatus: from,
		ToStatus:   to,
		Reason:     strings.TrimSpace(reason),
		Downstream: downstream,
		CreatedAt:  now,
	}
	task.Status = to
	l.state.ActionChanges = append(l.state.ActionChanges, change)
	return &l.state.ActionChanges[len(l.state.ActionChanges)-1]
}

func nextTaskStatus(current string, downstream bool) string {
	switch current {
	case domain.TaskCompleted:
		return domain.TaskStaleCompleted
	case domain.TaskStaleCompleted:
		return ""
	case domain.TaskBlocked:
		if downstream {
			return ""
		}
	case domain.TaskReviewRequired:
		if !downstream {
			return ""
		}
	}
	if downstream {
		return domain.TaskBlocked
	}
	return domain.TaskReviewRequired
}

func (l *Ledger) directTaskIDs(proposalID string) []string {
	ids := make([]string, 0)
	for _, task := range l.state.Tasks {
		if task.ProposalID == proposalID {
			ids = append(ids, task.ID)
		}
	}
	return ids
}

func (l *Ledger) downstreamTaskIDs(directIDs []string) []string {
	dependents := map[string][]string{}
	for _, task := range l.state.Tasks {
		for _, upstream := range task.DependsOnTaskIDs {
			dependents[upstream] = append(dependents[upstream], task.ID)
		}
	}
	direct := map[string]bool{}
	for _, id := range directIDs {
		direct[id] = true
	}
	visited := map[string]bool{}
	queue := append([]string(nil), directIDs...)
	result := make([]string, 0)
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, dependent := range dependents[current] {
			if direct[dependent] || visited[dependent] {
				continue
			}
			visited[dependent] = true
			result = append(result, dependent)
			queue = append(queue, dependent)
		}
	}
	return result
}

func mergeIDs(first, second []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(first)+len(second))
	for _, id := range append(append([]string(nil), first...), second...) {
		if seen[id] {
			continue
		}
		seen[id] = true
		result = append(result, id)
	}
	return result
}
