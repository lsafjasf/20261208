package archive

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"archiveentity/internal/model"
	"archiveentity/internal/store"
)

var (
	ErrConflict = errors.New("archive conflict")
	ErrEvidence = errors.New("untraceable evidence")
)

// Service applies archive operations to the JSON store. Every successful
// operation appends both a domain revision and an access-provenance event.
type Service struct {
	Store *store.FileStore
	Actor string
}

func New(st *store.FileStore) *Service {
	actor := os.Getenv("ARCHIVE_ACTOR")
	if strings.TrimSpace(actor) == "" {
		actor = "local-operator"
	}
	return &Service{Store: st, Actor: actor}
}

type transactFn func(*model.State, string) (map[string]string, error)

func (s *Service) transact(create bool, action, subject string, fn transactFn) (*model.State, error) {
	return s.Store.Update(create, func(st *model.State) error {
		if err := model.VerifyState(st); err != nil {
			return fmt.Errorf("refusing to modify a damaged provenance chain: %w", err)
		}
		at := model.Now()
		detail, err := fn(st, at)
		if err != nil {
			return err
		}
		_, err = st.AppendAccess(at, s.Actor, action, subject, detail)
		return err
	})
}

// Query logs read access and returns the state after the access event.
func (s *Service) Query(action, subject string, detail map[string]string, fn func(*model.State) error) (*model.State, error) {
	return s.transact(false, action, subject, func(st *model.State, at string) (map[string]string, error) {
		if err := fn(st); err != nil {
			return nil, err
		}
		return detail, nil
	})
}

func (s *Service) Init() (*model.State, error) {
	return s.transact(true, "init", "archive", func(st *model.State, at string) (map[string]string, error) {
		if len(st.Revisions) == 0 {
			_, err := st.AppendRevision(at, s.Actor, "init", func(r *model.Revision) {
				r.Note = "archive initialized"
			})
			return map[string]string{"schema": st.Schema}, err
		}
		return map[string]string{"schema": st.Schema, "status": "already initialized"}, nil
	})
}

// Verify checks both hash chains without writing provenance.
func (s *Service) Verify() (*model.State, error) {
	var out *model.State
	err := s.Store.Read(func(st *model.State) error {
		if err := model.VerifyState(st); err != nil {
			return err
		}
		out = st
		return nil
	})
	return out, err
}

// Export writes an immutable full-state snapshot as JSON.
func (s *Service) Export(path string) (string, error) {
	st, err := s.Query("export", path, map[string]string{"target": path}, func(*model.State) error { return nil })
	if err != nil {
		return "", err
	}
	raw, err := MarshalState(st)
	if err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return model.Fingerprint(st), nil
}
