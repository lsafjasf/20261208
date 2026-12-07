package ledger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func appendFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("打开账本文件失败: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("追加账本事件失败: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("刷盘账本事件失败: %w", err)
	}
	return nil
}

// WriteJSONAtomic 以临时文件 + rename 的方式原子写入 JSON。
func WriteJSONAtomic(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := marshalIndented(value)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("原子替换 %s 失败: %w", path, err)
	}
	return nil
}

// SaveSnapshot 保存一份不可变的发布快照，返回相对账本目录的路径。
func (l *Ledger) SaveSnapshot(version int, value any) (string, error) {
	name := fmt.Sprintf("snapshots/v%d.json", version)
	full := filepath.Join(l.dir, name)
	if err := WriteJSONAtomic(full, value); err != nil {
		return "", err
	}
	return name, nil
}

// ReadJSON 读取任意 JSON 文件。
func ReadJSON(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	return dec.Decode(dst)
}
