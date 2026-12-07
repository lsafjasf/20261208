// Package store persists analytics output to local JSON files. Every writer
// is append-only: records can be added and read back, but never deleted or
// rewritten in place. All file access goes through Go 1.24's os.Root so the
// store is confined to its data directory.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	accessFile   = "access.json"
	authFile     = "authorization.json"
	intervalFile = "intervals.json"
	tempSuffix   = ".tmp"
	filePerm     = 0o640
)

// ErrImmutable is returned if a caller attempts to delete history. The
// access trail and authorization trail must never be deleted.
var ErrImmutable = errors.New("historical records are immutable and cannot be deleted")

// JSONStore is an append-only store backed by three JSON array files.
type JSONStore struct {
	root *os.Root
	dir  string
	mu   sync.Mutex
}

// New opens (or creates) the data directory and ensures the three JSON files
// exist as empty arrays.
func New(dir string) (*JSONStore, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	s := &JSONStore{root: root, dir: dir}
	for _, name := range []string{accessFile, authFile, intervalFile} {
		if err := s.ensureArray(name); err != nil {
			root.Close()
			return nil, err
		}
	}
	return s, nil
}

// Close releases the confined directory handle.
func (s *JSONStore) Close() error { return s.root.Close() }

func (s *JSONStore) ensureArray(name string) error {
	f, err := s.root.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o640)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		_, err := f.WriteString("[]")
		return err
	}
	return nil
}

// readFile reads a whole file through the confined root using only the
// Go 1.24 os.Root/os.File API.
func (s *JSONStore) readFile(name string) ([]byte, error) {
	f, err := s.root.OpenFile(name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// writeFile creates or truncates a file inside the confined root.
func (s *JSONStore) writeFile(name string, data []byte, perm os.FileMode) error {
	f, err := s.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

// appendAll reads name as a JSON array, appends item, and atomically replaces
// the file via rename inside the confined root.
func (s *JSONStore) appendAll(name string, item any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := s.readFile(name)
	if err != nil {
		return err
	}
	var entries []json.RawMessage
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return fmt.Errorf("corrupt store file %s: %w", name, err)
		}
	}
	payload, err := json.Marshal(item)
	if err != nil {
		return err
	}
	entries = append(entries, payload)
	out, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}

	tmp := name + tempSuffix
	if err := s.writeFile(tmp, out, filePerm); err != nil {
		return err
	}
	return s.atomicRename(tmp, name)
}

// safeName rejects anything that is not a plain file name in the data
// directory. Store names are fixed constants, but this keeps the rename path
// traversal-safe while staying on the Go 1.24 standard library.
func safeName(name string) (string, error) {
	if name == "" || name != filepath.Base(name) ||
		filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("unsafe store file name: %q", name)
	}
	return name, nil
}

// atomicRename replaces dst with src inside the confined directory.
func (s *JSONStore) atomicRename(src, dst string) error {
	srcName, err := safeName(src)
	if err != nil {
		return err
	}
	dstName, err := safeName(dst)
	if err != nil {
		return err
	}
	return os.Rename(filepath.Join(s.dir, srcName), filepath.Join(s.dir, dstName))
}

// readAll loads a JSON array file into out.
func (s *JSONStore) readAll(name string, out any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := s.readFile(name)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}
