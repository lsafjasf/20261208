package freshsync

import "sort"

type MergeResult struct {
	Added     []string
	Changed   []string
	Unchanged []string
	Preserved []string
}

func mergeSnapshot(current map[string]Record, payload FetchPayload) MergeResult {
	result := MergeResult{
		Added:     make([]string, 0),
		Changed:   make([]string, 0),
		Unchanged: make([]string, 0),
		Preserved: make([]string, 0),
	}

	incomingIDs := make(map[string]struct{}, len(payload.Records))
	for _, record := range payload.Records {
		incomingIDs[record.ID] = struct{}{}
		existing, ok := current[record.ID]
		if !ok {
			current[record.ID] = record
			result.Added = append(result.Added, record.ID)
			continue
		}

		if record.Version > existing.Version ||
			(record.Version == existing.Version && record.Checksum != existing.Checksum) {
			current[record.ID] = record
			result.Changed = append(result.Changed, record.ID)
		} else {
			result.Unchanged = append(result.Unchanged, record.ID)
		}
	}

	for recordID := range current {
		if _, incoming := incomingIDs[recordID]; !incoming {
			result.Preserved = append(result.Preserved, recordID)
		}
	}

	sort.Strings(result.Added)
	sort.Strings(result.Changed)
	sort.Strings(result.Unchanged)
	sort.Strings(result.Preserved)
	return result
}

func recordVersions(records map[string]Record) map[string]int64 {
	versions := make(map[string]int64, len(records))
	for id, record := range records {
		versions[id] = record.Version
	}
	return versions
}
