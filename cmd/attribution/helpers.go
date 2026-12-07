package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"attribution/internal/domain"
	"attribution/internal/service"
	"attribution/internal/store"
)

func parseNow(value string) (time.Time, error) {
	if value == "" {
		return time.Now(), nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --now %q (want RFC3339): %w", value, err)
	}
	return t, nil
}

// openService loads an existing ledger or bootstraps a fresh one with the
// reference catalog so standalone ingest works.
func openService(dataDir string) (*service.Service, *domain.Store, error) {
	st, err := store.Load(dataDir)
	if err != nil {
		st = store.New(time.Now())
		svc, err := service.New(dataDir, st)
		if err != nil {
			return nil, nil, err
		}
		svc.EnsureCatalog()
		return svc, st, nil
	}
	svc, err := service.New(dataDir, st)
	if err != nil {
		return nil, nil, err
	}
	return svc, st, nil
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}
