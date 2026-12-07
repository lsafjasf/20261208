package grader

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

type Store struct {
	root string
}

type Activation struct {
	VersionID   string    `json:"version_id"`
	ActivatedAt time.Time `json:"activated_at"`
}

type ResultSnapshot struct {
	ID        string            `json:"id"`
	VersionID string            `json:"version_id"`
	CreatedAt time.Time         `json:"created_at"`
	Results   map[string]Result `json:"results"`
}

type SavedFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func NewStore(root string) (*Store, error) {
	for _, dir := range []string{
		filepath.Join(root, "versions"),
		filepath.Join(root, "snapshots"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create store directory: %w", err)
		}
	}
	return &Store{root: root}, nil
}

func (s *Store) SaveVersion(bundle VersionBundle) (SavedFile, error) {
	if err := validateBundleIdentity(bundle.ID); err != nil {
		return SavedFile{}, err
	}
	if err := validateBundle(bundle); err != nil {
		return SavedFile{}, err
	}
	path := filepath.Join(s.root, "versions", bundle.ID+".json")
	if err := writeJSONAtomic(path, bundle); err != nil {
		return SavedFile{}, err
	}
	digest, err := fileSHA256(path)
	if err != nil {
		return SavedFile{}, err
	}
	return SavedFile{Path: path, SHA256: digest}, nil
}

func (s *Store) LoadVersion(id string) (VersionBundle, error) {
	if err := validateBundleIdentity(id); err != nil {
		return VersionBundle{}, err
	}
	path := filepath.Join(s.root, "versions", id+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return VersionBundle{}, fmt.Errorf("read version %q: %w", id, err)
	}
	var bundle VersionBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return VersionBundle{}, fmt.Errorf("decode version %q: %w", id, err)
	}
	return bundle, nil
}

func (s *Store) Activate(versionID string) (SavedFile, error) {
	if err := validateBundleIdentity(versionID); err != nil {
		return SavedFile{}, err
	}
	if _, err := os.Stat(filepath.Join(s.root, "versions", versionID+".json")); err != nil {
		return SavedFile{}, fmt.Errorf("activate unknown version %q: %w", versionID, err)
	}
	path := filepath.Join(s.root, "current.json")
	activation := Activation{VersionID: versionID, ActivatedAt: time.Now().UTC()}
	if err := writeJSONAtomic(path, activation); err != nil {
		return SavedFile{}, err
	}
	digest, err := fileSHA256(path)
	if err != nil {
		return SavedFile{}, err
	}
	return SavedFile{Path: path, SHA256: digest}, nil
}

func (s *Store) Current() (Activation, error) {
	path := filepath.Join(s.root, "current.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return Activation{}, fmt.Errorf("read current activation: %w", err)
	}
	var activation Activation
	if err := json.Unmarshal(data, &activation); err != nil {
		return Activation{}, fmt.Errorf("decode current activation: %w", err)
	}
	return activation, nil
}

func (s *Store) SaveSnapshot(snapshot ResultSnapshot) (SavedFile, error) {
	if err := validateBundleIdentity(snapshot.ID); err != nil {
		return SavedFile{}, err
	}
	path := filepath.Join(s.root, "snapshots", snapshot.ID+".json")
	if err := writeJSONAtomic(path, snapshot); err != nil {
		return SavedFile{}, err
	}
	digest, err := fileSHA256(path)
	if err != nil {
		return SavedFile{}, err
	}
	return SavedFile{Path: path, SHA256: digest}, nil
}

func (s *Store) LoadSnapshot(id string) (ResultSnapshot, error) {
	if err := validateBundleIdentity(id); err != nil {
		return ResultSnapshot{}, err
	}
	path := filepath.Join(s.root, "snapshots", id+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return ResultSnapshot{}, fmt.Errorf("read snapshot %q: %w", id, err)
	}
	var snapshot ResultSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return ResultSnapshot{}, fmt.Errorf("decode snapshot %q: %w", id, err)
	}
	return snapshot, nil
}

func (s *Store) VersionPath(id string) string {
	return filepath.Join(s.root, "versions", id+".json")
}

func (s *Store) SnapshotPath(id string) string {
	return filepath.Join(s.root, "snapshots", id+".json")
}

func (s *Store) CurrentPath() string {
	return filepath.Join(s.root, "current.json")
}

func WriteJSONFile(path string, value any) (SavedFile, error) {
	if err := writeJSONAtomic(path, value); err != nil {
		return SavedFile{}, err
	}
	digest, err := fileSHA256(path)
	if err != nil {
		return SavedFile{}, err
	}
	return SavedFile{Path: path, SHA256: digest}, nil
}

func DigestFile(path string) (string, error) {
	return fileSHA256(path)
}

func validateBundle(bundle VersionBundle) error {
	if len(bundle.TeacherAdjustments) == 0 {
		return errors.New("version bundle must contain teacher adjustments together with thresholds")
	}
	if len(bundle.HiddenSamples) == 0 {
		return errors.New("version bundle must contain hidden samples for the consistency gate")
	}
	seen := make(map[string]bool)
	for _, adjustment := range bundle.TeacherAdjustments {
		if seen[adjustment.AnswerID] {
			return fmt.Errorf("duplicate teacher adjustment for answer %q", adjustment.AnswerID)
		}
		seen[adjustment.AnswerID] = true
	}
	return nil
}

func validateBundleIdentity(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("version id is required")
	}
	for _, r := range id {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			continue
		}
		return fmt.Errorf("invalid version id %q", id)
	}
	return nil
}

func writeJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", path, err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)

	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write temporary file for %s: %w", path, err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync temporary file for %s: %w", path, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary file for %s: %w", path, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
