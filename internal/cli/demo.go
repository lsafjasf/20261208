package cli

import (
	"fmt"
	"io"
	"time"

	"decisionledger/internal/domain"
	"decisionledger/internal/ledger"
	"decisionledger/internal/mock"
	"decisionledger/internal/store"
)

func runDemo(args []string, stdout, stderr io.Writer) int {
	fs, dir := newFlagSet("demo", stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	seed := mock.Fixture()
	state := &store.State{
		Topics:    seed.Topics,
		Meetings:  seed.Meetings,
		Disputes:  seed.Disputes,
		Proposals: seed.Proposals,
		Tasks:     seed.Tasks,
	}
	st := store.New(*dir)
	l := ledger.New(st, state)
	l.SetClock(func() time.Time {
		return time.Date(2026, 12, 8, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	})

	conclusion, err := l.LockConclusion(
		mock.TopicID,
		mock.TopicV1ID,
		"接口版本应保持在 Go 1.24 标准库，不要增加第三方依赖。",
		"林舟",
		[]string{mock.Discussion1, mock.Discussion2, mock.Discussion4},
	)
	if err != nil {
		return fail(stderr, "锁定结论失败: %v", err)
	}
	if err := l.Save(); err != nil {
		return fail(stderr, "保存锁定结果失败: %v", err)
	}
	fmt.Fprintln(stdout, "[1] 已锁定结论并保存参与人证据")
	fmt.Fprintf(stdout, "    %s\n", conclusion.Text)
	fmt.Fprintf(stdout, "    证据: %s / %s / %s\n",
		conclusion.Evidence[0].Participant,
		conclusion.Evidence[1].Participant,
		conclusion.Evidence[2].Participant)

	meeting, v2, _ := mock.SecondMeeting()
	if _, err := l.AddMeeting(meeting, v2); err != nil {
		return fail(stderr, "追加续会失败: %v", err)
	}
	if err := l.Save(); err != nil {
		return fail(stderr, "保存续会失败: %v", err)
	}
	fmt.Fprintln(stdout, "[2] 续会通过稳定议题 ID 连接新版本，近似措辞只标注不改写")
	fmt.Fprintf(stdout, "    %s -> %s (v%d -> v%d)\n",
		mock.TopicID, mock.TopicV2ID, v2.Version-1, v2.Version)
	v1 := versionByID(l, mock.TopicV1ID)
	if v1 == nil || v1.Conclusion == nil {
		return fail(stderr, "续会后原锁定结论丢失")
	}
	fmt.Fprintf(stdout, "    原结论保持不变: %s\n", v1.Conclusion.Text)
	if len(v1.Dissents) > 0 {
		fmt.Fprintf(stdout, "    反对意见仍保留: %s（%s）\n",
			v1.Dissents[0].Participant, v1.Dissents[0].DiscussionID)
	}

	withdrawal, err := l.WithdrawProposal(mock.ProposalID, "林舟", "续会认为锁定范围需要重新评估")
	if err != nil {
		return fail(stderr, "撤回提案失败: %v", err)
	}
	if err := l.Save(); err != nil {
		return fail(stderr, "保存撤回结果失败: %v", err)
	}
	fmt.Fprintln(stdout, "[3] 提案撤回已同步检查下游任务")
	fmt.Fprintf(stdout, "    直接: %v；下游: %v\n",
		withdrawal.DirectTaskIDs, withdrawal.DownstreamTaskIDs)
	fmt.Fprintf(stdout, "    行动变化记录: %d 条\n", len(withdrawal.Changes))

	if _, err := l.ReopenConclusion(mock.TopicID, mock.TopicV1ID, "许岚", "", "", nil); err != nil {
		fmt.Fprintf(stdout, "[4] 无依据重开被拒绝: %v\n", err)
	}
	record, err := l.ReopenConclusion(
		mock.TopicID,
		mock.TopicV1ID,
		"许岚",
		"续会发现标准库范围不足以覆盖导出场景",
		"2026-12-08 续会讨论 DISC-005 与风险复核记录",
		[]string{mock.Discussion5},
	)
	if err != nil {
		return fail(stderr, "带依据重开失败: %v", err)
	}
	fmt.Fprintln(stdout, "[5] 带依据重开成功，旧结论与异议进入历史")
	fmt.Fprintf(stdout, "    重开依据: %s\n", record.Basis)

	report := l.BuildReport()
	if err := l.Save(); err != nil {
		return fail(stderr, "保存最终状态失败: %v", err)
	}
	if err := l.SaveReport(report); err != nil {
		return fail(stderr, "保存报告失败: %v", err)
	}
	fmt.Fprintf(stdout, "\n数据目录: %s\n", st.Root())
	fmt.Fprintf(stdout, "未决争议: %d；行动变化: %d\n", countOpenDisputes(report.Disputes), len(report.ActionChanges))
	return 0
}

func versionByID(l *ledger.Ledger, versionID string) *domain.TopicVersion {
	for topicIndex := range l.State().Topics {
		topic := &l.State().Topics[topicIndex]
		for versionIndex := range topic.Versions {
			if topic.Versions[versionIndex].ID == versionID {
				return &topic.Versions[versionIndex]
			}
		}
	}
	return nil
}

func countOpenDisputes(disputes []domain.Dispute) int {
	count := 0
	for _, dispute := range disputes {
		if dispute.Status == domain.DisputeOpen {
			count++
		}
	}
	return count
}
