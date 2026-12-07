package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Store anchors every artifact under one artifact root directory.
type Store struct {
	Root string
}

func NewStore(root string) (*Store, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve artifact root %q: %w", root, err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("create artifact root %q: %w", abs, err)
	}
	return &Store{Root: abs}, nil
}

func (s *Store) Path(elem ...string) string {
	return filepath.Join(append([]string{s.Root}, elem...)...)
}

// MarshalJSONDocument renders indented JSON with a trailing newline, matching
// the evidence file convention used by every run.
func MarshalJSONDocument(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// WriteJSON marshals v and writes it to path with mode 0644.
func WriteJSON(path string, v any) ([]byte, error) {
	data, err := MarshalJSONDocument(v)
	if err != nil {
		return nil, err
	}
	if err := WriteBytes(path, data); err != nil {
		return nil, err
	}
	return data, nil
}

// WriteBytes creates parent directories and writes bytes atomically-ish via a
// direct write; evidence files are append-only at the run level.
func WriteBytes(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %q: %w", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %q: %w", path, err)
	}
	return nil
}

func SHA256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func SHA256File(path string) (string, int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	return SHA256Bytes(data), len(data), nil
}

// NewRunID builds a sortable, unique run identifier with a random suffix.
func NewRunID(kind string, now time.Time) string {
	var random [2]byte
	if _, err := rand.Read(random[:]); err != nil {
		// crypto/rand failure is not recoverable in practice; fall back to
		// the wall clock so the run still gets an identifier.
		random = [2]byte{byte(now.UnixNano() >> 8), byte(now.UnixNano())}
	}
	timestamp := now.UTC().Format("20060102T150405.000000Z")
	suffix := hex.EncodeToString(random[:])
	if kind == "rollback" {
		return "rollback-run-" + timestamp + "-" + suffix
	}
	return "run-" + timestamp + "-" + suffix
}

// AppendIndex appends one compact JSONL index entry for a completed run.
func AppendIndex(root string, entry IndexEntry) error {
	dir := filepath.Join(root, "runs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, "index.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open index.jsonl: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("append index.jsonl: %w", err)
	}
	return nil
}

// ReadIndex returns all index entries in append order.
func ReadIndex(root string) ([]IndexEntry, error) {
	data, err := os.ReadFile(filepath.Join(root, "runs", "index.jsonl"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	entries := []IndexEntry{}
	for _, line := range splitLines(string(data)) {
		if len(line) == 0 {
			continue
		}
		var entry IndexEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return nil, fmt.Errorf("parse index line %q: %w", line, err)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func splitLines(s string) []string {
	lines := []string{}
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
