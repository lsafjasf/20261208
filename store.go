package decisionchain

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const schemaVersion = "decisionchain/v1"

var dataFiles = []string{
	"meetings.json",
	"candidates.json",
	"decisions.json",
	"evidence.json",
	"actions.json",
	"links.json",
	"adjustments.json",
	"revocations.json",
	"changes.json",
}

// LoadDir reads the connected JSON files from a directory. Missing optional
// files are treated as empty collections so synthetic test datasets can be small.
func LoadDir(dir string) (*Dataset, error) {
	ds := &Dataset{}
	for _, name := range dataFiles {
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		if len(raw) == 0 {
			continue
		}
		switch name {
		case "meetings.json":
			var file File[Meeting]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Meetings = file.Items
		case "candidates.json":
			var file File[Candidate]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Candidates = file.Items
		case "decisions.json":
			var file File[Decision]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Decisions = file.Items
		case "evidence.json":
			var file File[Evidence]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Evidence = file.Items
		case "actions.json":
			var file File[Action]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Actions = file.Items
		case "links.json":
			var file File[Link]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Links = file.Items
		case "adjustments.json":
			var file File[Adjustment]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Adjustments = file.Items
		case "revocations.json":
			var file File[Revocation]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Revocations = file.Items
		case "changes.json":
			var file File[Change]
			if err := decodeEnvelope(raw, &file); err != nil {
				return nil, err
			}
			ds.Changes = file.Items
		}
	}
	return ds, nil
}

func decodeEnvelope(raw []byte, target any) error {
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

// WriteJSONFile writes indented JSON atomically beside the destination.
func WriteJSONFile(path string, value any) error {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".decisionchain-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary JSON: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary JSON: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
