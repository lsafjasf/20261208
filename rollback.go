package coursetrans

import (
	"encoding/json"
	"os"
	"time"
)

// RollbackResult records one manual rollback action.
type RollbackResult struct {
	At           time.Time `json:"at"`
	Success      bool      `json:"success"`
	RestoredFrom int       `json:"restored_from"`
	RestoredTo   int       `json:"restored_to"`
	LockedTerms  []string  `json:"locked_terms"`
	Note         string    `json:"note,omitempty"`
}

// RollbackFile is the separate JSON file collecting rollback results.
type RollbackFile struct {
	Results []RollbackResult `json:"rollbacks"`
}

// Rollback performs one manual rollback and appends the result to the file at
// path. The term anchors file is refreshed afterwards so both JSON files stay
// consistent.
func (g *Glossary) RollbackAndRecord(anchorsPath, rollbackPath, version string) (RollbackResult, error) {
	before := g.HistoryDepth()
	ok, err := g.Rollback()
	result := RollbackResult{
		At:           time.Now().UTC(),
		Success:      ok,
		RestoredFrom: before,
		RestoredTo:   g.HistoryDepth(),
		LockedTerms:  g.LockedTerms(),
	}
	if err != nil {
		return result, err
	}
	if !ok {
		result.Note = "no earlier locked term group available"
	}
	if saveErr := g.SaveAnchors(anchorsPath, version); saveErr != nil {
		return result, saveErr
	}
	if saveErr := appendRollback(rollbackPath, result); saveErr != nil {
		return result, saveErr
	}
	return result, nil
}

func appendRollback(path string, result RollbackResult) error {
	file := RollbackFile{}
	if data, err := os.ReadFile(path); err == nil {
		if jsonErr := json.Unmarshal(data, &file); jsonErr != nil {
			return jsonErr
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	file.Results = append(file.Results, result)
	return writeJSON(path, file)
}
