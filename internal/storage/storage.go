// Package storage 统一管理 data/ 与 output/ 下的 JSON 文件读写。
// 题目版本、样本门槛、教师说明、mock 样本、分析结果分别保存，互不覆盖。
package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func Load(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func SaveIndented(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
