package store

import (
	"context"
	"path/filepath"
)

// WriteReport stores a generated report (summary, consistency view, run
// report) as a standalone JSON file under the interview directory.
func (s *JSONStore) WriteReport(ctx context.Context, interviewID, name string, v any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.interviewDir(interviewID), "reports", name), v)
}
