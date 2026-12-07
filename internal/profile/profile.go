// Package profile builds key profiles (duplicate keys, empty keys,
// multiplicities) which are the basis for cardinality estimation.
package profile

import "sort"

// KeyProfile summarizes one source's join key.
type KeyProfile struct {
	SourceID      string         `json:"source_id"`
	TotalRows     int            `json:"total_rows"`
	DistinctKeys  int            `json:"distinct_keys"`
	EmptyKeyRows  int            `json:"empty_key_rows"`
	DuplicateRows int            `json:"duplicate_rows"`
	DuplicateKeys []string       `json:"duplicate_keys"`
	Multiplicity  map[string]int `json:"multiplicity"`
	MaxFanout     int            `json:"max_fanout"`
}

// Build counts occurrences of every key. Empty keys are counted separately
// because they must never participate in equality matching.
func Build(sourceID string, keys []string) KeyProfile {
	counts := make(map[string]int)
	empty := 0
	for _, k := range keys {
		if k == "" {
			empty++
			continue
		}
		counts[k]++
	}

	dupRows, maxFanout := 0, 0
	for _, n := range counts {
		if n > 1 {
			dupRows += n
		}
		if n > maxFanout {
			maxFanout = n
		}
	}

	dupKeys := make([]string, 0)
	for k, n := range counts {
		if n > 1 {
			dupKeys = append(dupKeys, k)
		}
	}
	sort.Strings(dupKeys)

	return KeyProfile{
		SourceID:      sourceID,
		TotalRows:     len(keys),
		DistinctKeys:  len(counts),
		EmptyKeyRows:  empty,
		DuplicateRows: dupRows,
		DuplicateKeys: dupKeys,
		Multiplicity:  counts,
		MaxFanout:     maxFanout,
	}
}
