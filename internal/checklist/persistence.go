// Package checklist 负责把迁移清单落成 JSON 文件，并与旧解释并存。
package checklist

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"

	"metricmigration/internal/migration"
)

// DefaultFileName 是迁移清单的默认 JSON 文件名。
const DefaultFileName = "migration_checklist.json"

// WriteJSON 将迁移清单以带缩进的 JSON 写入 dir/name。
//
// 该函数只新建/截断清单文件本身，绝不修改或删除任何旧解释文件，
// 旧解释同时保存在每个条目的 legacyExplanation 字段中原样保留。
func WriteJSON(dir, name string, list migration.Checklist) (string, error) {
	if name == "" {
		name = DefaultFileName
	}
	if err := os.MkdirAll(dir, fs.ModePerm); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)

	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')

	// 使用独立文件写入，旧解释文件不在此路径上，天然并存。
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}
