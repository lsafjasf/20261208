package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"evidenceledger/internal/domain"
)

const (
	registryFile           = "registry.json"
	attachmentManifestDir  = "attachments"
	attachmentManifestName = "manifest.json"
	signOffDir             = "signoffs"
	reportFile             = "coverage-report.json"
)

// Store 基于一个本地数据目录持久化台账，全部数据以 JSON 文件保留版本。
type Store struct {
	root string
}

func New(root string) *Store {
	return &Store{root: root}
}

func (s *Store) RegistryPath() string { return filepath.Join(s.root, registryFile) }
func (s *Store) AttachmentManifestPath() string {
	return filepath.Join(s.root, attachmentManifestDir, attachmentManifestName)
}
func (s *Store) SignOffDir() string { return filepath.Join(s.root, signOffDir) }
func (s *Store) ReportPath() string { return filepath.Join(s.root, reportFile) }

// LoadRegistry 读取台账；首次使用、文件尚不存在时返回空台账。
func (s *Store) LoadRegistry() (*domain.Registry, error) {
	data, err := os.ReadFile(s.RegistryPath())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &domain.Registry{}, nil
		}
		return nil, err
	}
	registry := &domain.Registry{}
	if err := json.Unmarshal(data, registry); err != nil {
		return nil, err
	}
	return registry, nil
}

func (s *Store) SaveRegistry(registry *domain.Registry) error {
	return writeJSON(s.RegistryPath(), registry)
}

// SaveReport 持久化一次覆盖评估结果。
func (s *Store) SaveReport(report any) error {
	return writeJSON(s.ReportPath(), report)
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func readJSON(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}
