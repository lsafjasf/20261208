package store

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	"evidencechain/internal/domain"
)

func (s *JSONStore) noticeDir(interviewID, fragmentID string) string {
	return filepath.Join(s.fragDir(interviewID, fragmentID), "notices")
}

// AppendNotice stores one change notice as its own JSON file, never touching
// the locked human excerpt.
func (s *JSONStore) AppendNotice(ctx context.Context, interviewID, fragmentID string, n domain.ChangeNotice) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := s.noticeDir(interviewID, fragmentID)
	name := n.CreatedAt.UTC().Format("20060102T150405.000000000") + "-" + n.Kind + ".json"
	return writeJSON(filepath.Join(dir, name), n)
}

// ListNotices returns change notices for a fragment, oldest first.
func (s *JSONStore) ListNotices(ctx context.Context, interviewID, fragmentID string) ([]domain.ChangeNotice, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.noticeDir(interviewID, fragmentID))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	out := make([]domain.ChangeNotice, 0, len(names))
	for _, name := range names {
		var n domain.ChangeNotice
		if err := readJSON(filepath.Join(s.noticeDir(interviewID, fragmentID), name), &n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}
