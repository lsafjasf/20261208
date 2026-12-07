// Package manifest pins one batch's import/repair/retry results and all
// checksums into a single JSON file per batch. The manifest is self-sealing:
// manifest_sha256 covers the canonical JSON body with that field blanked, and
// Verify recomputes both the seal and every referenced artifact checksum.
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/lsafjasf/20261208/internal/model"
	"github.com/lsafjasf/20261208/internal/repair"
)

// SchemaVersion is the manifest schema identifier.
const SchemaVersion = "batch-fix-manifest/v1"

// SourceInfo records the input artifacts of the batch with checksums.
type SourceInfo struct {
	Root         string `json:"root,omitempty"`
	BatchDir     string `json:"batch_dir"`
	ImportFile   string `json:"import_file"`
	ImportSHA256 string `json:"import_sha256,omitempty"`
	RulesFile    string `json:"rules_file"`
	RulesSHA256  string `json:"rules_sha256,omitempty"`
	FixesFile    string `json:"fixes_file,omitempty"`
	FixesSHA256  string `json:"fixes_sha256,omitempty"`
	RetryFile    string `json:"retry_file,omitempty"`
	RetrySHA256  string `json:"retry_sha256,omitempty"`
}

// Checksums aggregates artifact and evidence digests.
type Checksums struct {
	RulesJSON   string            `json:"rules_json_sha256,omitempty"`
	FixesCSV    string            `json:"fixes_csv_sha256,omitempty"`
	RetryCSV    string            `json:"retry_csv_sha256,omitempty"`
	RawEvidence map[string]string `json:"raw_evidence_sha256,omitempty"` // root-relative path -> sha256
	ManifestSHA string            `json:"manifest_sha256,omitempty"`
}

// Manifest is the per-batch pinned repair result document.
type Manifest struct {
	Schema      string               `json:"schema"`
	BatchID     string               `json:"batch_id"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
	RuleVersion string               `json:"rule_version"`
	PrimaryKey  string               `json:"primary_key"`
	Source      SourceInfo           `json:"source"`
	Attempts    []*model.BatchResult `json:"attempts"`
	Fixes       []repair.FixItem     `json:"fixes,omitempty"`
	Checksums   Checksums            `json:"checksums"`
}

// New creates a manifest with schema and timestamps.
func New(batchID, ruleVersion, primaryKey string) *Manifest {
	now := time.Now()
	return &Manifest{
		Schema:      SchemaVersion,
		BatchID:     batchID,
		CreatedAt:   now,
		UpdatedAt:   now,
		RuleVersion: ruleVersion,
		PrimaryKey:  primaryKey,
		Attempts:    []*model.BatchResult{},
		Checksums:   Checksums{RawEvidence: map[string]string{}},
	}
}

// UpsertAttempt appends or replaces the attempt with the same AttemptID so
// re-running a submission never duplicates an attempt section.
func (m *Manifest) UpsertAttempt(res *model.BatchResult) {
	for i, existing := range m.Attempts {
		if existing.AttemptID == res.AttemptID && existing.Purpose == res.Purpose {
			m.Attempts[i] = res
			m.UpdatedAt = time.Now()
			return
		}
	}
	m.Attempts = append(m.Attempts, res)
	m.UpdatedAt = time.Now()
}

// Attempt returns the attempt with the given id, or nil.
func (m *Manifest) Attempt(attemptID string) *model.BatchResult {
	for _, a := range m.Attempts {
		if a.AttemptID == attemptID {
			return a
		}
	}
	return nil
}

// Save seals and atomically writes the manifest as indented JSON.
func (m *Manifest) Save(path string) error {
	if err := m.Seal(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".manifest-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// Seal computes manifest_sha256 over the canonical body with the seal field
// blanked and stores it in m.Checksums.ManifestSHA.
func (m *Manifest) Seal() error {
	copy := *m
	copy.Checksums = m.Checksums
	copy.Checksums.ManifestSHA = ""
	body, err := json.MarshalIndent(&copy, "", "  ")
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	m.Checksums.ManifestSHA = hex.EncodeToString(sum[:])
	return nil
}

// Load reads a manifest from disk.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("manifest: parse %s: %w", path, err)
	}
	return &m, nil
}

// VerifyOptions controls verification.
type VerifyOptions struct {
	// Root resolves root-relative artifact paths. Empty means the manifest
	// directory's parent... callers normally pass the workspace root.
	Root string
}

// Verify recomputes the self-seal and every pinned file/evidence checksum.
func Verify(path string, opts VerifyOptions) (*Manifest, error) {
	m, err := Load(path)
	if err != nil {
		return nil, err
	}
	storedSeal := m.Checksums.ManifestSHA
	if storedSeal == "" {
		return nil, errors.New("manifest: missing manifest_sha256 seal")
	}
	sealed := *m
	sealed.Checksums = m.Checksums
	sealed.Checksums.ManifestSHA = ""
	body, err := json.MarshalIndent(&sealed, "", "  ")
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	if got := hex.EncodeToString(sum[:]); got != storedSeal {
		return nil, fmt.Errorf("manifest: seal mismatch: stored %s computed %s (manifest tampered?)", storedSeal[:12], got[:12])
	}

	root := opts.Root
	if root == "" {
		root = filepath.Dir(path)
	}
	check := func(rel, want string) error {
		if rel == "" || want == "" {
			return nil
		}
		full := rel
		if !filepath.IsAbs(rel) {
			full = filepath.Join(root, rel)
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("manifest: artifact %s unreadable: %w", rel, err)
		}
		got := model.SHA256Hex(data)
		if got != want {
			return fmt.Errorf("manifest: checksum mismatch for %s: want %s got %s", rel, want[:12], got[:12])
		}
		return nil
	}
	if err := check(m.Source.ImportFile, m.Source.ImportSHA256); err != nil {
		return nil, err
	}
	if err := check(m.Source.RulesFile, m.Source.RulesSHA256); err != nil {
		return nil, err
	}
	if err := check(m.Source.FixesFile, m.Source.FixesSHA256); err != nil {
		return nil, err
	}
	if err := check(m.Source.RetryFile, m.Source.RetrySHA256); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(m.Checksums.RawEvidence))
	for rel := range m.Checksums.RawEvidence {
		keys = append(keys, rel)
	}
	sort.Strings(keys)
	for _, rel := range keys {
		if err := check(rel, m.Checksums.RawEvidence[rel]); err != nil {
			return nil, err
		}
	}
	return m, nil
}
