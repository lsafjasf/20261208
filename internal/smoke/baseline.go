package smoke

import (
	"errors"
	"os"
	"sort"
)

func LoadBaselineHistory(path string) (BaselineHistory, error) {
	var history BaselineHistory
	err := readJSON(path, &history)
	if errors.Is(err, os.ErrNotExist) {
		return BaselineHistory{Schema: SchemaVersion, NextSeq: 1}, nil
	}
	if err != nil {
		return BaselineHistory{}, err
	}
	if history.Schema == "" {
		history.Schema = SchemaVersion
	}
	for _, attempt := range history.Attempts {
		if attempt.Seq >= history.NextSeq {
			history.NextSeq = attempt.Seq + 1
		}
	}
	if history.NextSeq < 1 {
		history.NextSeq = 1
	}
	return history, nil
}

func SaveBaselineHistory(path string, history BaselineHistory) error {
	history.Schema = SchemaVersion
	return writeJSON(path, history)
}

func (h *BaselineHistory) Append(attempt AttemptRecord) {
	if h.Schema == "" {
		h.Schema = SchemaVersion
	}
	if h.NextSeq < 1 {
		h.NextSeq = 1
	}
	attempt.Seq = h.NextSeq
	h.NextSeq++
	h.Attempts = append(h.Attempts, attempt)
}

func (h BaselineHistory) LatestAttempt(service, version, excludeRunID string) (AttemptRecord, bool) {
	var latest AttemptRecord
	found := false
	for _, attempt := range h.Attempts {
		if attempt.Service != service || attempt.Version != version || attempt.RunID == excludeRunID {
			continue
		}
		if !found || attempt.Seq > latest.Seq {
			latest = attempt
			found = true
		}
	}
	return latest, found
}

func (h BaselineHistory) OldVersions(service, currentVersion string) []OldVersionResult {
	latestByVersion := make(map[string]AttemptRecord)
	for _, attempt := range h.Attempts {
		if attempt.Service != service || attempt.Version == currentVersion {
			continue
		}
		if existing, ok := latestByVersion[attempt.Version]; !ok || attempt.Seq > existing.Seq {
			latestByVersion[attempt.Version] = attempt
		}
	}

	results := make([]OldVersionResult, 0, len(latestByVersion))
	for _, attempt := range latestByVersion {
		results = append(results, OldVersionResult{
			Version:     attempt.Version,
			RunID:       attempt.RunID,
			CompletedAt: attempt.CompletedAt,
			Healthy:     attempt.Healthy,
			Summary:     attempt.Summary,
			Probes:      cloneProbes(attempt.Probes),
			UsedForGate: false,
		})
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].CompletedAt.After(results[j].CompletedAt)
	})
	return results
}

func FindBaselineProbe(probes []BaselineProbe, name string) (BaselineProbe, bool) {
	for _, probe := range probes {
		if probe.Name == name {
			return probe, true
		}
	}
	return BaselineProbe{}, false
}

func cloneProbes(probes []BaselineProbe) []BaselineProbe {
	return append([]BaselineProbe(nil), probes...)
}
