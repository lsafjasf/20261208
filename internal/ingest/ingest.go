// Package ingest loads mock source rows into typed records and restores
// their original join keys.
package ingest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"joinaudit/internal/model"
)

// Load reads one source file and converts each JSON object into a Record.
// The original key is extracted from the source's configured key field and
// retained verbatim, including empty-string keys.
func Load(root string, src model.Source) ([]model.Record, error) {
	raw, err := os.ReadFile(filepath.Join(root, src.Path))
	if err != nil {
		return nil, fmt.Errorf("load source %s: %w", src.ID, err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("parse source %s: %w", src.ID, err)
	}

	records := make([]model.Record, 0, len(rows))
	for i, fields := range rows {
		recordID, _ := fields["record_id"].(string)
		if recordID == "" {
			return nil, fmt.Errorf("source %s row %d missing record_id", src.ID, i)
		}
		key, _ := fields[src.KeyField].(string)
		records = append(records, model.Record{
			SourceID: src.ID,
			RecordID: recordID,
			Key:      key,
			Fields:   fields,
		})
	}
	return records, nil
}

// ApplyPermission redacts configured fields from a copy of the record when
// the role's grant for the source is "redact".
func ApplyPermission(rec model.Record, grant model.SourceGrant) model.Record {
	if grant.Access != "redact" || len(grant.RedactFields) == 0 {
		return rec
	}
	out := model.Record{
		SourceID: rec.SourceID, RecordID: rec.RecordID, Key: rec.Key,
		Fields: make(map[string]any, len(rec.Fields)),
	}
	for k, v := range rec.Fields {
		out.Fields[k] = v
	}
	for _, f := range grant.RedactFields {
		if _, ok := out.Fields[f]; ok {
			out.Fields[f] = "***REDACTED***"
		}
	}
	return out
}
