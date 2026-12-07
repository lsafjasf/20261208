package main

import (
	"fmt"
	"time"
)

// CloneRows returns shallow copies of the row maps so migration never mutates
// the pristine mock fixture.
func CloneRows(rows []map[string]any) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		copied := make(map[string]any, len(row))
		for key, value := range row {
			copied[key] = value
		}
		out[i] = copied
	}
	return out
}

// ApplyAutomaticSubset builds the migration output using only the mappings
// classified as auto. Blocked / watch / no-impact fields are passed through
// untouched; optional added fields are never populated with defaults.
func ApplyAutomaticSubset(sc *Scenario, plan Plan, runID string, generatedAt time.Time) (*MigratedFile, error) {
	appliedIDs := make([]string, 0, len(plan.AutoMigratable))
	for _, m := range plan.AutoMigratable {
		appliedIDs = append(appliedIDs, m.MappingID)
	}

	unresolvedIDs := []string{}
	for _, m := range plan.Mappings {
		if m.Decision == DecisionBlocked || m.Decision == DecisionWatch {
			unresolvedIDs = append(unresolvedIDs, m.MappingID)
		}
	}

	rows := CloneRows(sc.Records.Rows)
	for _, m := range plan.AutoMigratable {
		ch := sc.ChangeByID(m.MappingID)
		if ch == nil {
			return nil, fmt.Errorf("mapping %s has no scenario change spec", m.MappingID)
		}
		if err := applyChange(ch, rows); err != nil {
			return nil, fmt.Errorf("apply %s: %w", m.MappingID, err)
		}
	}

	return &MigratedFile{
		Kind:               KindMigrated,
		RunID:              runID,
		GeneratedAt:        generatedAt,
		AppliedMappingIDs:  appliedIDs,
		UnresolvedFieldIDs: unresolvedIDs,
		Records: RecordSet{
			Seed:   sc.Records.Seed,
			Source: sc.Records.Source + " | automatic subset",
			Rows:   rows,
		},
	}, nil
}

func applyChange(ch *ChangeSpec, rows []map[string]any) error {
	switch ch.MappingMode {
	case "add-optional":
		// The new optional field stays absent until upstream writes it.
		// Injecting a default here would mask the structural risk.
		return nil
	case "rename":
		if ch.Old == nil || ch.New == nil {
			return fmt.Errorf("rename mapping requires old and new fields")
		}
		for _, row := range rows {
			value, exists := row[ch.Old.Name]
			if !exists {
				continue
			}
			row[ch.New.Name] = value
			delete(row, ch.Old.Name)
		}
		return nil
	case "type_change":
		return applyTypeChange(ch, rows)
	default:
		return fmt.Errorf("unsupported mapping mode %q", ch.MappingMode)
	}
}

func applyTypeChange(ch *ChangeSpec, rows []map[string]any) error {
	if ch.Old == nil || ch.New == nil {
		return fmt.Errorf("type_change mapping requires old and new fields")
	}
	switch ch.Transform {
	case "widen-int32-to-int64-preserve-value":
		for rowIndex, row := range rows {
			value, exists := row[ch.Old.Name]
			if !exists {
				continue
			}
			wide, ok := isIntegerValue(value)
			if !ok {
				return fmt.Errorf("row %d: value %v is not an integer for %s -> %s",
					rowIndex+1, value, ch.Old.Type, ch.New.Type)
			}
			row[ch.New.Name] = wide
		}
		return nil
	case "validate-containment-preserve-value":
		for rowIndex, row := range rows {
			value, exists := row[ch.Old.Name]
			if !exists {
				continue
			}
			if reason := fitReason(ch.New.Type, value); reason != "" {
				return fmt.Errorf("row %d: preserved value fails %s: %s", rowIndex+1, ch.New.Type, reason)
			}
		}
		return nil
	default:
		// A type_change classified as auto without a dedicated transform is
		// still value-preserving: the containment check already proved fit.
		return nil
	}
}
