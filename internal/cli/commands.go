package cli

import (
	"fmt"
	"path/filepath"

	"summaryrank/internal/model"
	"summaryrank/internal/rehearse"
	"summaryrank/internal/store"
	"summaryrank/internal/summary"
)

// cmdRehearse 在本地 mock 集上演练候选原因并落盘报告。
func cmdRehearse(c Config, args []string) error {
	profile, err := loadProfile(c)
	if err != nil {
		return err
	}
	var mf model.MetricFile
	mockRel := "testdata/mock/mock_metrics.json"
	if err := store.LoadJSON(filepath.Join(c.Root, mockRel), &mf); err != nil {
		return err
	}
	report := rehearse.Run(c.Now, profile.Scales, mf.Metrics, rehearse.DefaultCandidates())
	outRel := "mock_rehearsal.json"
	if _, err := store.WriteJSON(filepath.Join(c.OutDir, outRel), report); err != nil {
		return err
	}
	fmt.Printf("rehearsal written to %s; recommended=%s\n",
		filepath.Join(c.OutDir, outRel), report.RecommendedID)
	return nil
}

// cmdFreeze 冻结一轮输入并生成该轮摘要（JSON + Markdown）。
func cmdFreeze(c Config, args []string) error {
	roundID, ok := flagValue(args, "--round")
	if !ok {
		return fmt.Errorf("freeze requires --round <id>")
	}
	metricsRel, _ := flagValue(args, "--metrics")
	paragraphsRel, _ := flagValue(args, "--paragraphs")
	note, _ := flagValue(args, "--note")
	if metricsRel == "" || paragraphsRel == "" {
		return fmt.Errorf("freeze requires --metrics and --paragraphs")
	}

	profile, err := loadProfile(c)
	if err != nil {
		return err
	}
	locks, err := loadLocks(c)
	if err != nil {
		return err
	}
	metrics, err := loadMetrics(c, metricsRel)
	if err != nil {
		return err
	}
	paragraphs, err := loadParagraphs(c, paragraphsRel)
	if err != nil {
		return err
	}
	hashes, err := sourceHashes(c, []string{weightsPath, locksPath, metricsRel, paragraphsRel})
	if err != nil {
		return err
	}

	snap := model.Snapshot{
		SchemaVersion: "summaryrank.snapshot/v1",
		RoundID:       roundID,
		FrozenAt:      c.Now,
		WeightProfile: profile,
		Metrics:       metrics,
		Paragraphs:    paragraphs,
		Locks:         locks,
		SourceSha256:  hashes,
		Note:          note,
	}

	st, err := store.LoadState(c.statePath())
	if err != nil {
		return err
	}
	rec, err := st.Freeze(c.stateDir(), snap)
	if err != nil {
		return err
	}
	lockCount := 0
	for _, l := range locks {
		if hasLockParagraph(l.ParagraphID, paragraphs) {
			lockCount++
		}
	}
	st.Events = append(st.Events, store.Event{
		At:      c.Now,
		Type:    "freeze",
		RoundID: roundID,
		Detail: fmt.Sprintf("metrics=%d paragraphs=%d locks=%d inputSha=%s",
			len(metrics), len(paragraphs), lockCount, store.Short(rec.InputCanonicalSha256)),
	})
	if err := st.Save(c.statePath()); err != nil {
		return err
	}

	frozen, err := st.LoadSnapshot(c.stateDir(), roundID)
	if err != nil {
		return err
	}
	s := buildSummary(frozen, c.Now)
	if err := writeSummary(c, roundID, s, nil); err != nil {
		return err
	}
	fmt.Printf("round %s frozen; snapshot=%s inputSha=%s\n",
		roundID, rec.SnapshotPath, store.Short(rec.InputCanonicalSha256))
	return nil
}

func hasLockParagraph(paragraphID string, ps []model.Paragraph) bool {
	for _, p := range ps {
		if p.ID == paragraphID {
			return true
		}
	}
	return false
}

// cmdReceive 把冻结后到达的指标登记到 inbox，绝不并入任何已冻结轮次。
func cmdReceive(c Config, args []string) error {
	inboxRel, ok := flagValue(args, "--inbox")
	if !ok {
		return fmt.Errorf("receive requires --inbox <path>")
	}
	var in model.InboxMetricFile
	if err := store.LoadJSON(absOrJoin(c.Root, inboxRel), &in); err != nil {
		return err
	}
	ids := make([]string, 0, len(in.Metrics))
	for _, m := range in.Metrics {
		ids = append(ids, m.ID)
	}
	st, err := store.LoadState(c.statePath())
	if err != nil {
		return err
	}
	st.Events = append(st.Events, store.Event{
		At:     c.Now,
		Type:   "receive",
		Detail: fmt.Sprintf("inbox=%s metrics=%v (not merged into any frozen round)", filepath.Base(inboxRel), ids),
	})
	if err := st.Save(c.statePath()); err != nil {
		return err
	}

	// 重新渲染当前冻结轮次，验证迟到指标未混入。
	s, err := renderCurrent(c, st.CurrentRoundID)
	if err != nil {
		return err
	}
	tag := flagName(args, "--tag", st.CurrentRoundID+"-postlate")
	if err := writeSummaryNamed(c, tag, s, nil); err != nil {
		return err
	}
	fmt.Printf("late metrics %v recorded in inbox; frozen round %s unchanged\n", ids, st.CurrentRoundID)
	return nil
}

func renderCurrent(c Config, roundID string) (summary.Summary, error) {
	st, err := store.LoadState(c.statePath())
	if err != nil {
		return summary.Summary{}, err
	}
	snap, err := st.LoadSnapshot(c.stateDir(), roundID)
	if err != nil {
		return summary.Summary{}, err
	}
	return buildSummary(snap, c.Now), nil
}

func flagName(args []string, name, def string) string {
	if v, ok := flagValue(args, name); ok {
		return v
	}
	return def
}
