package ledger_test

import (
	"testing"

	"decisionledger/internal/domain"
	"decisionledger/internal/ledger"
	"decisionledger/internal/mock"
)

func TestWithdrawalChecksDirectAndDownstreamTasks(t *testing.T) {
	l := newFixtureLedger(t)
	result, err := l.WithdrawProposal(mock.ProposalID, "林舟", "续会认为锁定范围需要重新评估")
	if err != nil {
		t.Fatalf("撤回失败: %v", err)
	}
	if len(result.DirectTaskIDs) != 2 {
		t.Fatalf("应有两条直接任务，得到 %#v", result.DirectTaskIDs)
	}
	if len(result.DownstreamTaskIDs) != 2 {
		t.Fatalf("应沿依赖图发现两条下游任务，得到 %#v", result.DownstreamTaskIDs)
	}
	if len(result.AffectedTaskIDs) != 4 || len(result.Changes) != 4 {
		t.Fatalf("直接与下游任务都应记录变化，得到 %#v", result)
	}

	requireTaskStatus(t, l, "TASK-API-01", domain.TaskReviewRequired)
	requireTaskStatus(t, l, "TASK-API-02", domain.TaskStaleCompleted)
	requireTaskStatus(t, l, "TASK-DOC-01", domain.TaskBlocked)
	requireTaskStatus(t, l, "TASK-REL-01", domain.TaskBlocked)
	requireTaskStatus(t, l, "TASK-OBS-01", domain.TaskPlanned)

	proposal := findProposal(t, l, mock.ProposalID)
	if proposal.Status != domain.ProposalWithdrawn || proposal.WithdrawReason == "" {
		t.Fatal("提案撤回状态和原因必须保留")
	}
	if len(l.State().ActionChanges) != 4 {
		t.Fatal("行动变化必须单独保存在状态记录中")
	}
	downstreamCount := 0
	for _, change := range l.State().ActionChanges {
		if change.Kind == domain.ActionDownstreamCheck && change.Downstream {
			downstreamCount++
		}
	}
	if downstreamCount != 2 {
		t.Fatalf("应记录两条下游检查变化，得到 %d", downstreamCount)
	}

	repeat, err := l.WithdrawProposal(mock.ProposalID, "林舟", "重复提交")
	if err != nil {
		t.Fatalf("重复撤回应幂等返回: %v", err)
	}
	if !repeat.AlreadyWithdrawn || len(repeat.Changes) != 0 || len(l.State().ActionChanges) != 4 {
		t.Fatal("重复撤回不能产生第二份行动变化")
	}
}

func requireTaskStatus(t *testing.T, l *ledger.Ledger, taskID, want string) {
	t.Helper()
	for _, task := range l.State().Tasks {
		if task.ID == taskID {
			if task.Status != want {
				t.Fatalf("任务 %s 状态应为 %s，得到 %s", taskID, want, task.Status)
			}
			return
		}
	}
	t.Fatalf("缺少任务 %s", taskID)
}

func findProposal(t *testing.T, l *ledger.Ledger, proposalID string) *domain.Proposal {
	t.Helper()
	for index := range l.State().Proposals {
		if l.State().Proposals[index].ID == proposalID {
			return &l.State().Proposals[index]
		}
	}
	t.Fatalf("缺少提案 %s", proposalID)
	return nil
}
