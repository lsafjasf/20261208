package cli

import (
	"fmt"
	"io"

	"decisionledger/internal/domain"
	"decisionledger/internal/ledger"
	"decisionledger/internal/store"
)

func openLedger(dir string) (*ledger.Ledger, error) {
	return ledger.Open(store.New(dir))
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	fs, dir := newFlagSet("status", stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	l, err := openLedger(*dir)
	if err != nil {
		return fail(stderr, "读取数据失败: %v", err)
	}
	state := l.State()
	if len(state.Topics) == 0 {
		fmt.Fprintln(stdout, "尚未初始化数据，请先运行 demo。")
		return 0
	}
	for _, topic := range state.Topics {
		fmt.Fprintf(stdout, "议题 %s  %s\n", topic.ID, topic.Title)
		for _, version := range topic.Versions {
			conclusion := "未锁定"
			if version.Conclusion != nil {
				conclusion = version.Conclusion.Text
			}
			fmt.Fprintf(stdout, "  v%d %s [%s] 讨论=%d 异议=%d\n",
				version.Version, version.ID, version.Status, len(version.Discussions), len(version.Dissents))
			fmt.Fprintf(stdout, "    结论: %s\n", conclusion)
		}
	}
	fmt.Fprintln(stdout, "\n提案:")
	for _, proposal := range state.Proposals {
		fmt.Fprintf(stdout, "  %s [%s] %s\n", proposal.ID, proposal.Status, proposal.Text)
	}
	fmt.Fprintln(stdout, "任务:")
	for _, task := range state.Tasks {
		fmt.Fprintf(stdout, "  %s [%s] %s\n", task.ID, task.Status, task.Title)
	}
	return 0
}

func runReport(args []string, stdout, stderr io.Writer) int {
	fs, dir := newFlagSet("report", stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	l, err := openLedger(*dir)
	if err != nil {
		return fail(stderr, "读取数据失败: %v", err)
	}
	report := l.BuildReport()
	if err := l.SaveReport(report); err != nil {
		return fail(stderr, "写出报告失败: %v", err)
	}
	fmt.Fprintf(stdout, "报告已写入 %s\n", l.StoreReportPath())
	fmt.Fprintf(stdout, "议题=%d 未决争议=%d 行动变化=%d\n",
		len(report.Topics), countOpenDisputes(report.Disputes), len(report.ActionChanges))
	return 0
}

func runLock(args []string, stdout, stderr io.Writer) int {
	fs, dir := newFlagSet("lock", stderr)
	topic := fs.String("topic", "", "稳定议题 ID")
	version := fs.String("version", "", "议题版本 ID")
	text := fs.String("text", "", "结论文本")
	by := fs.String("by", "", "锁定人")
	evidence := fs.String("evidence", "", "参与人讨论 ID，逗号分隔")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *topic == "" || *version == "" || *text == "" || *by == "" {
		return fail(stderr, "lock 需要 -topic、-version、-text、-by")
	}
	l, err := openLedger(*dir)
	if err != nil {
		return fail(stderr, "读取数据失败: %v", err)
	}
	conclusion, err := l.LockConclusion(*topic, *version, *text, *by, splitList(*evidence))
	if err != nil {
		return fail(stderr, "锁定失败: %v", err)
	}
	if err := l.Save(); err != nil {
		return fail(stderr, "保存失败: %v", err)
	}
	fmt.Fprintf(stdout, "已锁定 %s v%d，参与人证据 %d 条\n",
		*version, conclusion.Version, len(conclusion.Evidence))
	return 0
}

func runDiscuss(args []string, stdout, stderr io.Writer) int {
	fs, dir := newFlagSet("discuss", stderr)
	topic := fs.String("topic", "", "稳定议题 ID")
	version := fs.String("version", "", "议题版本 ID")
	id := fs.String("id", "", "新讨论 ID")
	participant := fs.String("participant", "", "参与人")
	text := fs.String("text", "", "发言原文")
	stance := fs.String("stance", domain.StanceNeutral, "proposal|support|oppose|neutral")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *topic == "" || *version == "" || *id == "" || *participant == "" || *text == "" {
		return fail(stderr, "discuss 需要 -topic、-version、-id、-participant、-text")
	}
	l, err := openLedger(*dir)
	if err != nil {
		return fail(stderr, "读取数据失败: %v", err)
	}
	discussion, err := l.AddDiscussion(*topic, *version, domain.Discussion{
		ID: *id, Participant: *participant, Text: *text, Stance: *stance,
	})
	if err != nil {
		return fail(stderr, "追加讨论失败: %v", err)
	}
	if err := l.Save(); err != nil {
		return fail(stderr, "保存失败: %v", err)
	}
	fmt.Fprintf(stdout, "已追加 %s，相似标注 %d 条\n", discussion.ID, len(discussion.Similar))
	return 0
}

func runWithdraw(args []string, stdout, stderr io.Writer) int {
	fs, dir := newFlagSet("withdraw", stderr)
	proposal := fs.String("proposal", "", "提案 ID")
	by := fs.String("by", "", "操作人")
	reason := fs.String("reason", "", "撤回原因")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *proposal == "" || *by == "" || *reason == "" {
		return fail(stderr, "withdraw 需要 -proposal、-by、-reason")
	}
	l, err := openLedger(*dir)
	if err != nil {
		return fail(stderr, "读取数据失败: %v", err)
	}
	result, err := l.WithdrawProposal(*proposal, *by, *reason)
	if err != nil {
		return fail(stderr, "撤回失败: %v", err)
	}
	if err := l.Save(); err != nil {
		return fail(stderr, "保存失败: %v", err)
	}
	fmt.Fprintf(stdout, "提案 %s 已撤回；直接任务=%d 下游任务=%d 变化=%d\n",
		*proposal, len(result.DirectTaskIDs), len(result.DownstreamTaskIDs), len(result.Changes))
	return 0
}

func runReopen(args []string, stdout, stderr io.Writer) int {
	fs, dir := newFlagSet("reopen", stderr)
	topic := fs.String("topic", "", "稳定议题 ID")
	version := fs.String("version", "", "议题版本 ID")
	actor := fs.String("actor", "", "操作人")
	reason := fs.String("reason", "", "重开理由")
	basis := fs.String("basis", "", "重开依据")
	evidence := fs.String("evidence", "", "讨论证据 ID，逗号分隔")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *topic == "" || *version == "" || *actor == "" || *reason == "" || *basis == "" {
		return fail(stderr, "重开需要 -topic、-version、-actor、-reason、-basis")
	}
	l, err := openLedger(*dir)
	if err != nil {
		return fail(stderr, "读取数据失败: %v", err)
	}
	record, err := l.ReopenConclusion(*topic, *version, *actor, *reason, *basis, splitList(*evidence))
	if err != nil {
		return fail(stderr, "重开失败: %v", err)
	}
	if err := l.Save(); err != nil {
		return fail(stderr, "保存失败: %v", err)
	}
	fmt.Fprintf(stdout, "已重开 %s；记录 %s\n", *version, record.ID)
	return 0
}
