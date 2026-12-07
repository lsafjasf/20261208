// Package store 负责工程 JSON 的原子读写：
// 先写同目录临时文件并 Sync，再 rename 覆盖，避免半写状态。
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"questionclusters/internal/domain"
)

// Load 读取并反序列化工程文件；文件不存在时返回错误由调用方处理。
func Load(path string) (*domain.Project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var project domain.Project
	if err := json.Unmarshal(data, &project); err != nil {
		return nil, err
	}
	return &project, nil
}

// Save 以缩进 JSON 原子落盘。
func Save(path string, project *domain.Project) error {
	dir := filepath.Dir(path)
	if dir == "" || dir == "." {
		return errors.New("project path must include an explicit directory")
	}
	data, err := json.MarshalIndent(project, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".project-*.tmp")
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
