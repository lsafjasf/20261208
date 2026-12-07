package evidencepack

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const supplementLedger = "supplements.json"

// SupplementRecord documents one补包: which original package it extends,
// which missing kind it fills, and where its payload lives. It never edits
// the original package directory or the original check results.
type SupplementRecord struct {
	SupplementID string    `json:"supplement_id"`
	PackageID    string    `json:"package_id"`
	Kind         Kind      `json:"kind"`
	ArtifactID   string    `json:"artifact_id"`
	Title        string    `json:"title"`
	ContentSHA   string    `json:"content_sha256"`
	StoredPath   string    `json:"stored_path"`
	CreatedAt    time.Time `json:"created_at"`
	Note         string    `json:"note"`
}

// loadLedger reads an append-only JSON array ledger; missing means empty.
func (s *Store) loadLedger(name string, v any) error {
	data, err := os.ReadFile(s.ledgerPath(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

// appendLedger rewrites the ledger file with one extra record. The ledger
// lives under ledgers/, never inside a package directory, so package state
// is not modified. The ledger itself is replaced atomically.
func (s *Store) appendLedger(name string, records any) error {
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	path := s.ledgerPath(name)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

// Supplement adds evidence for a kind that was missing in the original
// package. The original check results stay as recorded; the new payload is
// stored separately under ledgers/supplements and logged in the ledger.
func (s *Store) Supplement(pkgID string, art Artifact, now time.Time) (*SupplementRecord, error) {
	if !art.Kind.Valid() {
		return nil, fmt.Errorf("未知证据类型: %q", art.Kind)
	}
	pkg, err := s.Get(pkgID)
	if err != nil {
		return nil, fmt.Errorf("原证据包不存在: %w", err)
	}
	if findArtifact(pkg, art.Kind) != nil {
		return nil, fmt.Errorf("%s 在原包中已存在，补包不能改写原检查结果", art.Kind.Name())
	}

	var records []SupplementRecord
	if err := s.loadLedger(supplementLedger, &records); err != nil {
		return nil, err
	}
	for _, rec := range records {
		if rec.PackageID == pkgID && rec.Kind == art.Kind {
			return nil, fmt.Errorf("%w: %s 的 %s 已补过", ErrExists, pkgID, art.Kind.Name())
		}
	}

	rel := filepath.ToSlash(filepath.Join("ledgers", "supplements", pkgID, string(art.Kind), art.ID+".bin"))
	full := filepath.Join(s.root, filepath.FromSlash(rel))
	if err := writeFileExclusive(full, art.Content); err != nil {
		return nil, err
	}

	rec := SupplementRecord{
		SupplementID: fmt.Sprintf("supp-%s-%s", pkgID, art.Kind),
		PackageID:    pkgID,
		Kind:         art.Kind,
		ArtifactID:   art.ID,
		Title:        art.Title,
		ContentSHA:   hashBytes(art.Content),
		StoredPath:   rel,
		CreatedAt:    now.UTC(),
		Note:         "补包独立存储；原包检查结果保持不变",
	}
	records = append(records, rec)
	sort.Slice(records, func(i, j int) bool {
		if records[i].PackageID != records[j].PackageID {
			return records[i].PackageID < records[j].PackageID
		}
		return records[i].Kind < records[j].Kind
	})
	if err := s.appendLedger(supplementLedger, records); err != nil {
		return nil, err
	}
	return &rec, nil
}

// Supplements returns all supplement records, optionally filtered by package.
func (s *Store) Supplements(pkgID string) ([]SupplementRecord, error) {
	var records []SupplementRecord
	if err := s.loadLedger(supplementLedger, &records); err != nil {
		return nil, err
	}
	if pkgID == "" {
		return records, nil
	}
	var out []SupplementRecord
	for _, rec := range records {
		if rec.PackageID == pkgID {
			out = append(out, rec)
		}
	}
	return out, nil
}
