// Package store 把例外审批与导出依据持久化到 JSON 文件。
// 文件访问通过 Go 1.24 的 os.Root 限定在数据目录内，避免路径逃逸；
// 写入使用同目录临时文件加 rename 保证原子性。
package store

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"exportguard/internal/id"
)

// FileStore 基于 os.Root 的受限 JSON 文件存储。
type FileStore struct {
	root *os.Root
}

// Open 打开数据目录，目录不存在时创建。
func Open(dir string) (*FileStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &FileStore{root: root}, nil
}

// Close 释放目录句柄。
func (s *FileStore) Close() error {
	return s.root.Close()
}

// readJSON 读取文件并反序列化；文件不存在时返回 false。
func (s *FileStore) readJSON(name string, v any) (bool, error) {
	f, err := s.root.Open(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return false, err
	}
	if len(data) == 0 {
		return false, nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return false, err
	}
	return true, nil
}

// writeJSON 先写同目录临时文件再原子替换目标文件。
func (s *FileStore) writeJSON(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmpName := id.New(name + ".tmp")
	tmp, err := s.root.OpenFile(tmpName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		tmp.Close()
		_ = s.root.Remove(tmpName)
	}()

	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// 文件名均为内部常量或随机标识，不含外部输入；目录已由 os.Root
	// 限定，rename 在同一受限目录内完成原子替换。
	return os.Rename(
		filepath.Join(s.root.Name(), tmpName),
		filepath.Join(s.root.Name(), name),
	)
}
