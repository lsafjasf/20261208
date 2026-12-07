package decisionchain

// SaveDataset writes all connected JSON files using the same v1 envelopes
// consumed by LoadDir. It is used by explicit mutation commands; read-only
// report/mock/impact commands never call it.
func SaveDataset(dir string, dataset *Dataset) error {
	files := []struct {
		name  string
		value any
	}{
		{"meetings.json", File[Meeting]{Schema: schemaVersion, Items: dataset.Meetings}},
		{"candidates.json", File[Candidate]{Schema: schemaVersion, Items: dataset.Candidates}},
		{"decisions.json", File[Decision]{Schema: schemaVersion, Items: dataset.Decisions}},
		{"evidence.json", File[Evidence]{Schema: schemaVersion, Items: dataset.Evidence}},
		{"actions.json", File[Action]{Schema: schemaVersion, Items: dataset.Actions}},
		{"links.json", File[Link]{Schema: schemaVersion, Items: dataset.Links}},
		{"adjustments.json", File[Adjustment]{Schema: schemaVersion, Items: dataset.Adjustments}},
		{"revocations.json", File[Revocation]{Schema: schemaVersion, Items: dataset.Revocations}},
		{"changes.json", File[Change]{Schema: schemaVersion, Items: dataset.Changes}},
	}
	for _, file := range files {
		if err := WriteJSONFile(joinPath(dir, file.name), file.value); err != nil {
			return err
		}
	}
	return nil
}

func joinPath(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}
