package report

import (
	"fmt"

	"joinaudit/internal/join"
	"joinaudit/internal/model"
)

// BuildSamples selects one mapping sample per important case and verifies
// that every output row can be traced back to the exact original records.
// fanoutKeys lists keys whose right-side multiplicity exceeds one, i.e. the
// genuine one-to-many cases.
func BuildSamples(res join.Result, left, right []model.Record,
	fanoutKeys map[string]bool, maxPerCase int) []Sample {
	leftIdx := indexRecords(left)
	rightIdx := indexRecords(right)

	if maxPerCase <= 0 {
		maxPerCase = 2
	}

	var samples []Sample
	samples = append(samples, selectRows(res.Rows, "one-to-many fanout",
		func(r join.OutputRow) bool {
			return r.Right != nil && fanoutKeys[r.JoinKey]
		},
		maxPerCase, leftIdx, rightIdx)...)
	samples = append(samples, selectRows(res.Rows, "exception-flagged match",
		func(r join.OutputRow) bool { return r.ExceptionKey != "" && r.Status == join.StatusFlagged },
		maxPerCase, leftIdx, rightIdx)...)
	samples = append(samples, selectRows(res.Rows, "unmatched left row",
		func(r join.OutputRow) bool { return r.Status == join.StatusUnmatched },
		maxPerCase, leftIdx, rightIdx)...)
	samples = append(samples, selectRows(res.Quarantined, "empty key isolated",
		func(r join.OutputRow) bool { return r.Status == join.StatusEmptyKey },
		maxPerCase, leftIdx, rightIdx)...)
	samples = append(samples, selectRows(res.Quarantined, "quarantined by exception rule",
		func(r join.OutputRow) bool { return r.Status == join.StatusQuarantined },
		maxPerCase, leftIdx, rightIdx)...)
	return samples
}

func selectRows(rows []join.OutputRow, caseName string,
	match func(join.OutputRow) bool, limit int,
	leftIdx, rightIdx map[string]model.Record) []Sample {

	var out []Sample
	for _, row := range rows {
		if !match(row) {
			continue
		}
		out = append(out, verify(row, caseName, leftIdx, rightIdx))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func verify(row join.OutputRow, caseName string,
	leftIdx, rightIdx map[string]model.Record) Sample {

	s := Sample{Case: caseName, OutputRow: row}

	lr, ok := leftIdx[row.Left.RecordID]
	if !ok {
		s.TraceNote = "FAIL: left record_id not found in original source"
		return s
	}
	if lr.Key != row.Left.OriginalKey {
		s.TraceNote = "FAIL: stored original key differs from source record"
		return s
	}
	s.LeftRecord = &lr

	if row.Right != nil {
		rr, ok := rightIdx[row.Right.RecordID]
		if !ok {
			s.TraceNote = "FAIL: right record_id not found in original source"
			return s
		}
		if rr.Key != row.Right.OriginalKey {
			s.TraceNote = "FAIL: stored original key differs from source record"
			return s
		}
		s.RightRecord = &rr
	}

	s.TraceOK = true
	s.TraceNote = fmt.Sprintf(
		"OK: row %s resolves to original %s record %s (key %q)%s",
		row.RowID, row.Left.Source, row.Left.RecordID, row.Left.OriginalKey,
		rightSuffix(row))
	return s
}

func rightSuffix(row join.OutputRow) string {
	if row.Right == nil {
		return " with no right match"
	}
	return fmt.Sprintf(" and %s record %s (key %q)",
		row.Right.Source, row.Right.RecordID, row.Right.OriginalKey)
}

func indexRecords(records []model.Record) map[string]model.Record {
	idx := make(map[string]model.Record, len(records))
	for _, r := range records {
		idx[r.RecordID] = r
	}
	return idx
}

// AllTraceOK reports whether every sample resolved to original records.
func AllTraceOK(samples []Sample) bool {
	for _, s := range samples {
		if !s.TraceOK {
			return false
		}
	}
	return true
}
