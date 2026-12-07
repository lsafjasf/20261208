package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"archiveentity/internal/model"
)

func TestUpdateCreatesBackupAndRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.json")
	s := New(path)
	if _, err := s.Update(false, func(*model.State) error { return nil }); !errors.Is(err, ErrNoState) {
		t.Fatalf("missing state error=%v", err)
	}
	st, err := s.Update(true, func(st *model.State) error {
		st.Records = append(st.Records, model.Record{ID: "r1", Kind: "person", Name: "李伟", SourceID: "s1", Context: "ctx"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Records) != 1 {
		t.Fatalf("records=%d", len(st.Records))
	}
	_, err = s.Update(false, func(st *model.State) error {
		st.Records[0].Context = "changed"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	var got *model.State
	if err := s.Read(func(st *model.State) error {
		got = st
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got.Records[0].Context != "changed" {
		t.Fatalf("round trip context=%q", got.Records[0].Context)
	}
}

func TestConcurrentUpdatesAreSerialized(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.json")
	s := New(path)
	if _, err := s.Init(); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.Update(false, func(st *model.State) error {
				st.Records = append(st.Records, model.Record{ID: fmt.Sprintf("r-%d", i)})
				return nil
			})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent update: %v", err)
		}
	}
	if err := s.Read(func(st *model.State) error {
		if len(st.Records) != 20 {
			t.Fatalf("lost update: records=%d", len(st.Records))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
