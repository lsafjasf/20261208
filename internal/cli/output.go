package cli

import (
	"path/filepath"

	"summaryrank/internal/backfill"
	"summaryrank/internal/render"
	"summaryrank/internal/store"
	"summaryrank/internal/summary"
)

// writeSummary 同时写 state/summaries 下的 JSON 与 artifacts 根下的 md/json。
func writeSummary(c Config, name string, s summary.Summary, bf *backfill.Report) error {
	return writeSummaryNamed(c, name, s, bf)
}

func writeSummaryNamed(c Config, name string, s summary.Summary, bf *backfill.Report) error {
	payload := any(s)
	if bf != nil {
		payload = backfill.BackfillSummary{Summary: s, Backfill: bf}
	}
	if _, err := store.WriteJSON(
		filepath.Join(c.OutDir, "state", "summaries", name+".json"), payload); err != nil {
		return err
	}
	if _, err := store.WriteJSON(
		filepath.Join(c.OutDir, "summary-"+name+".json"), payload); err != nil {
		return err
	}
	md := render.Summary(s, bf)
	return store.WriteText(filepath.Join(c.OutDir, "summary-"+name+".md"), md)
}
