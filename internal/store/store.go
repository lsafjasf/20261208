package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"classroom/internal/domain"
)

const schemaVersion = 1

var ErrNotFound = errors.New("project file not found")

// Load 读取工程 JSON。文件不存在时返回包装了 ErrNotFound 的错误。
func Load(path string) (*domain.Project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
		}
		return nil, err
	}
	var p domain.Project
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("解析工程文件失败: %w", err)
	}
	if p.SchemaVersion != schemaVersion {
		return nil, fmt.Errorf("不支持的 schema 版本: %d", p.SchemaVersion)
	}
	return &p, nil
}

// Save 以缩进 JSON 原子写入，避免中途失败破坏旧文件。
func Save(path string, p *domain.Project) error {
	p.SchemaVersion = schemaVersion
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".project-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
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
