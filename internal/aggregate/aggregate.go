// Package aggregate computes window metrics from fact records under a
// caliber. Window assignment uses event time; late counters use ingest time.
package aggregate

import (
	"sort"

	"attribution/internal/domain"
	"attribution/internal/timewin"
)

// ActiveCaliber returns the caliber version effective at the start of the
// event window (effective_from <= window start), i.e. the caliber that was
// in force for the business events in that window.
func ActiveCaliber(calibers []domain.Caliber, windowID, metric string) domain.Caliber {
	windowStart := timewin.Start(windowID)
	var active *domain.Caliber
	for i := range calibers {
		c := &calibers[i]
		if c.Metric != metric {
			continue
		}
		if !c.EffectiveFrom.After(windowStart) {
			if active == nil || c.EffectiveFrom.After(active.EffectiveFrom) {
				active = c
			}
		}
	}
	if active == nil && len(calibers) > 0 {
		return calibers[0]
	}
	return *active
}

// PreviousCaliber returns the immediately preceding caliber version for the
// same metric, used for caliber bridging (e.g. v2 paid vs v1 created).
func PreviousCaliber(calibers []domain.Caliber, currentID, metric string) (domain.Caliber, bool) {
	var current *domain.Caliber
	for i := range calibers {
		if calibers[i].ID == currentID && calibers[i].Metric == metric {
			current = &calibers[i]
			break
		}
	}
	if current == nil {
		return domain.Caliber{}, false
	}
	var prev *domain.Caliber
	for i := range calibers {
		c := &calibers[i]
		if c.Metric != metric || c.ID == currentID {
			continue
		}
		if c.Seq < current.Seq && (prev == nil || c.Seq > prev.Seq) {
			prev = c
		}
	}
	if prev == nil {
		return domain.Caliber{}, false
	}
	return *prev, true
}

func statusAllowed(c domain.Caliber, status string) bool {
	if len(c.IncludeStatuses) == 0 {
		return true
	}
	for _, s := range c.IncludeStatuses {
		if s == status {
			return true
		}
	}
	return false
}

// WindowRecords returns all records whose EVENT time falls in windowID.
func WindowRecords(records []domain.Record, windowID string) []domain.Record {
	out := make([]domain.Record, 0)
	for _, r := range records {
		if timewin.WindowForEvent(r.EventTime) == windowID {
			out = append(out, r)
		}
	}
	return out
}

// Build computes the aggregate for one window under the given caliber.
func Build(windowID, metric string, caliber domain.Caliber, records []domain.Record) domain.Agg {
	agg := domain.Agg{
		WindowID:  windowID,
		Metric:    metric,
		CaliberID: caliber.ID,
		BySource:  []domain.SourceAgg{},
		RecordIDs: []string{},
	}
	sourceIndex := map[string]int{}
	windowRecords := WindowRecords(records, windowID)
	for _, r := range windowRecords {
		if !statusAllowed(caliber, r.Status) {
			continue
		}
		agg.Value += r.Value
		agg.RecordCount++
		agg.RecordIDs = append(agg.RecordIDs, r.RecordID)

		if timewin.IsLate(r.EventTime, r.IngestTime) {
			agg.LateRecordCount++
			agg.LateValue += r.Value
		}

		idx, ok := sourceIndex[r.Source]
		if !ok {
			agg.BySource = append(agg.BySource, domain.SourceAgg{Source: r.Source})
			idx = len(agg.BySource) - 1
			sourceIndex[r.Source] = idx
		}
		agg.BySource[idx].Value += r.Value
		agg.BySource[idx].Count++
	}

	sort.SliceStable(agg.BySource, func(i, j int) bool {
		if agg.BySource[i].Value != agg.BySource[j].Value {
			return agg.BySource[i].Value > agg.BySource[j].Value
		}
		return agg.BySource[i].Source < agg.BySource[j].Source
	})
	sort.Strings(agg.RecordIDs)
	return agg
}

// ValueUnderCaliber recomputes a window value under an arbitrary caliber
// (used for the v1/v2 bridge on the 2026-12-07 window).
func ValueUnderCaliber(windowID, metric string, caliber domain.Caliber, records []domain.Record) float64 {
	return Build(windowID, metric, caliber, records).Value
}
