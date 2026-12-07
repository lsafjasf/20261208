// Package join executes the cross-source equality join, isolates empty keys,
// applies exception rules and emits fully traceable output rows.
package join

import (
	"sort"

	"joinaudit/internal/model"
)

const (
	StatusMatched     = "matched"
	StatusUnmatched   = "unmatched_left"
	StatusEmptyKey    = "empty_key_isolated"
	StatusQuarantined = "quarantined_exception"
	StatusFlagged     = "matched_flagged_exception"
)

// OutputRow is one post-join row. Left and right references always point
// back to the original source records and their original keys.
type OutputRow struct {
	RowID         string               `json:"row_id"`
	JoinKey       string               `json:"join_key"`
	Status        string               `json:"status"`
	Left          model.RecordRef      `json:"left"`
	Right         *model.RecordRef     `json:"right,omitempty"`
	ExceptionKey  string               `json:"exception_key,omitempty"`
	ExceptionRule *model.ExceptionRule `json:"exception_rule,omitempty"`
	LeftFields    map[string]any       `json:"left_fields,omitempty"`
	RightFields   map[string]any       `json:"right_fields,omitempty"`
}

// Result holds output rows plus counters needed by the diff report.
type Result struct {
	Rows          []OutputRow
	Quarantined   []OutputRow
	MatchedRows   int
	UnmatchedRows int
	EmptyKeyRows  int
	ExceptionHits map[string]int
	FanoutByKey   map[string]int
}

type indexedKey struct {
	key     string
	records []model.Record
}

// Run performs a left or inner equality join. Empty keys on either side are
// never matched against each other; left empty-key rows are isolated.
func Run(left, right []model.Record, exceptions map[string]model.ExceptionRule, mode string) Result {
	index := make(map[string][]model.Record)
	for _, r := range right {
		if r.Key == "" {
			continue // empty right keys cannot participate in equality matching
		}
		index[r.Key] = append(index[r.Key], r)
	}

	res := Result{
		ExceptionHits: map[string]int{},
		FanoutByKey:   map[string]int{},
	}

	for _, l := range left {
		if l.Key == "" {
			res.EmptyKeyRows++
			res.Quarantined = append(res.Quarantined, emptyRow(l))
			continue
		}

		matches := index[l.Key]
		if len(matches) == 0 {
			res.UnmatchedRows++
			if mode != "inner" {
				res.Rows = append(res.Rows, unmatchedRow(l))
			}
			continue
		}

		rule, hasRule := exceptions[l.Key]
		if hasRule && rule.Action == "quarantine" {
			for _, r := range matches {
				res.Quarantined = append(res.Quarantined,
					quarantinedRow(l, r, rule))
			}
			res.ExceptionHits[l.Key] += len(matches)
			continue
		}

		for _, r := range matches {
			row := matchedRow(l, r)
			if hasRule {
				row.Status = StatusFlagged
				row.ExceptionKey = l.Key
				row.ExceptionRule = &rule
				res.ExceptionHits[l.Key]++
			}
			res.Rows = append(res.Rows, row)
			res.MatchedRows++
			res.FanoutByKey[l.Key]++
		}
	}

	sort.SliceStable(res.Rows, func(i, j int) bool {
		if res.Rows[i].JoinKey == res.Rows[j].JoinKey {
			return res.Rows[i].Left.RecordID < res.Rows[j].Left.RecordID
		}
		return res.Rows[i].JoinKey < res.Rows[j].JoinKey
	})
	sort.SliceStable(res.Quarantined, func(i, j int) bool {
		return res.Quarantined[i].Left.RecordID < res.Quarantined[j].Left.RecordID
	})
	return res
}

func ref(rec model.Record) model.RecordRef {
	return model.RecordRef{Source: rec.SourceID, RecordID: rec.RecordID, OriginalKey: rec.Key}
}

func matchedRow(l, r model.Record) OutputRow {
	right := ref(r)
	return OutputRow{
		RowID:       l.RecordID + "||" + r.RecordID,
		JoinKey:     l.Key,
		Status:      StatusMatched,
		Left:        ref(l),
		Right:       &right,
		LeftFields:  l.Fields,
		RightFields: r.Fields,
	}
}

func unmatchedRow(l model.Record) OutputRow {
	return OutputRow{
		RowID:      l.RecordID + "||<null>",
		JoinKey:    l.Key,
		Status:     StatusUnmatched,
		Left:       ref(l),
		LeftFields: l.Fields,
	}
}

func emptyRow(l model.Record) OutputRow {
	return OutputRow{
		RowID:      l.RecordID + "||<empty-key>",
		JoinKey:    "",
		Status:     StatusEmptyKey,
		Left:       ref(l),
		LeftFields: l.Fields,
	}
}

func quarantinedRow(l, r model.Record, rule model.ExceptionRule) OutputRow {
	right := ref(r)
	ruleCopy := rule
	return OutputRow{
		RowID:         l.RecordID + "||" + r.RecordID,
		JoinKey:       l.Key,
		Status:        StatusQuarantined,
		Left:          ref(l),
		Right:         &right,
		ExceptionKey:  l.Key,
		ExceptionRule: &ruleCopy,
		LeftFields:    l.Fields,
		RightFields:   r.Fields,
	}
}
