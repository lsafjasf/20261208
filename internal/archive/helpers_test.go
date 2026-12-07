package archive_test

import (
	"path/filepath"
	"testing"

	"archiveentity/internal/archive"
	"archiveentity/internal/mockdata"
	"archiveentity/internal/model"
	"archiveentity/internal/store"
)

func newService(t *testing.T) (*archive.Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.json")
	svc := archive.New(store.New(path))
	if _, err := svc.Init(); err != nil {
		t.Fatalf("init: %v", err)
	}
	return svc, path
}

func replayMock(t *testing.T, svc *archive.Service) archive.ImportResult {
	t.Helper()
	res, err := svc.Import(mockdata.ReplayJSON, "test-mock")
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	return res
}

func loadState(t *testing.T, svc *archive.Service) *model.State {
	t.Helper()
	var st *model.State
	if err := svc.Store.Read(func(s *model.State) error {
		st = s
		return nil
	}); err != nil {
		t.Fatalf("load: %v", err)
	}
	return st
}

func expand(t *testing.T, st *model.State, id string) model.EntityView {
	t.Helper()
	v, err := st.ExpandEntity(id)
	if err != nil {
		t.Fatalf("expand %s: %v", id, err)
	}
	return v
}
