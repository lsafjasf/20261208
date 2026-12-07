// Package report turns a join result, profiles, estimate and guard decision
// into a before/after diff report and traceable mapping samples.
package report

import (
	"sort"

	"joinaudit/internal/estimate"
	"joinaudit/internal/guard"
	"joinaudit/internal/join"
	"joinaudit/internal/model"
	"joinaudit/internal/profile"
)

// KeyStat reports the fanout of one duplicated join key.
type KeyStat struct {
	Key        string `json:"key"`
	LeftCount  int    `json:"left_count"`
	RightCount int    `json:"right_count"`
	OutputRows int    `json:"output_rows"`
}

// Diff is the join-before/after difference report.
type Diff struct {
	JoinID            string            `json:"join_id"`
	Mode              string            `json:"mode"`
	BeforeLeftRows    int               `json:"before_left_rows"`
	BeforeRightRows   int               `json:"before_right_rows"`
	AfterRows         int               `json:"after_rows"`
	QuarantinedRows   int               `json:"quarantined_rows"`
	MatchedRows       int               `json:"matched_rows"`
	UnmatchedRows     int               `json:"unmatched_left_rows"`
	EmptyKeyLeftRows  int               `json:"empty_key_left_rows"`
	EmptyKeyRightRows int               `json:"empty_key_right_rows"`
	RowDelta          int               `json:"row_delta_vs_left"`
	RowMultiplier     float64           `json:"row_multiplier_vs_left"`
	DuplicateKeyStats []KeyStat         `json:"duplicate_key_stats"`
	ExceptionHits     map[string]int    `json:"exception_hits"`
	Estimate          estimate.Estimate `json:"estimate"`
	Decision          guard.Decision    `json:"decision"`
}

// BuildDiff assembles the diff, including per duplicate-key fanout stats.
func BuildDiff(joinID, mode string, lp, rp profile.KeyProfile, res join.Result,
	est estimate.Estimate, dec guard.Decision) Diff {

	keys := map[string]struct{}{}
	for _, k := range lp.DuplicateKeys {
		keys[k] = struct{}{}
	}
	for _, k := range rp.DuplicateKeys {
		keys[k] = struct{}{}
	}
	ordered := make([]string, 0, len(keys))
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)

	stats := make([]KeyStat, 0, len(ordered))
	for _, k := range ordered {
		stats = append(stats, KeyStat{
			Key:        k,
			LeftCount:  lp.Multiplicity[k],
			RightCount: rp.Multiplicity[k],
			OutputRows: res.FanoutByKey[k],
		})
	}

	mult := 0.0
	if lp.TotalRows > 0 {
		mult = float64(len(res.Rows)) / float64(lp.TotalRows)
	}

	return Diff{
		JoinID:            joinID,
		Mode:              mode,
		BeforeLeftRows:    lp.TotalRows,
		BeforeRightRows:   rp.TotalRows,
		AfterRows:         len(res.Rows),
		QuarantinedRows:   len(res.Quarantined),
		MatchedRows:       res.MatchedRows,
		UnmatchedRows:     res.UnmatchedRows,
		EmptyKeyLeftRows:  lp.EmptyKeyRows,
		EmptyKeyRightRows: rp.EmptyKeyRows,
		RowDelta:          len(res.Rows) - lp.TotalRows,
		RowMultiplier:     round2(mult),
		DuplicateKeyStats: stats,
		ExceptionHits:     res.ExceptionHits,
		Estimate:          est,
		Decision:          dec,
	}
}

// Sample is a verified mapping sample with both original records attached.
type Sample struct {
	Case        string         `json:"case"`
	OutputRow   join.OutputRow `json:"output_row"`
	LeftRecord  *model.Record  `json:"left_original_record,omitempty"`
	RightRecord *model.Record  `json:"right_original_record,omitempty"`
	TraceOK     bool           `json:"trace_verified"`
	TraceNote   string         `json:"trace_note"`
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
