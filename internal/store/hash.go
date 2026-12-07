package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

// CanonicalJSON 以稳定字段顺序序列化（Go encoding/json 按 struct 字段顺序，
// map 按键排序），保证同一输入得到一致字节。
func CanonicalJSON(v any) ([]byte, error) {
	return json.Marshal(v)
}

// HashBytes 返回十六进制 SHA-256。
func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// HashJSON 返回规范化 JSON 的 SHA-256。
func HashJSON(v any) (string, error) {
	b, err := CanonicalJSON(v)
	if err != nil {
		return "", err
	}
	return HashBytes(b), nil
}

// Short 返回前 12 位短指纹。
func Short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// WriteText 写入 UTF-8 文本（自动建目录）。
func WriteText(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}
