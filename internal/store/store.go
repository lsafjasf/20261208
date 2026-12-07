// Package store persists small audit documents (permissions, source registry,
// exception rules, approvals) as JSON files keyed by their original key.
// Every Put/Get round trip restores the entry by that key.
package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

var ErrNotFound = errors.New("key not found in json store")

// JSONMap is a string-keyed document store backed by one JSON object.
type JSONMap[T any] struct {
	path string
	data map[string]T
}

func Open[T any](path string) (*JSONMap[T], error) {
	s := &JSONMap[T]{path: path, data: map[string]T{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("open store %s: %w", path, err)
	}
	if err := decodeJSON(raw, &s.data); err != nil {
		return nil, fmt.Errorf("decode store %s: %w", path, err)
	}
	return s, nil
}

func (s *JSONMap[T]) Get(key string) (T, error) {
	v, ok := s.data[key]
	if !ok {
		var zero T
		return zero, fmt.Errorf("%w: %q", ErrNotFound, key)
	}
	return v, nil
}

func (s *JSONMap[T]) Put(key string, value T) {
	s.data[key] = value
}

func (s *JSONMap[T]) Delete(key string) {
	delete(s.data, key)
}

func (s *JSONMap[T]) Keys() []string {
	keys := make([]string, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (s *JSONMap[T]) All() map[string]T {
	out := make(map[string]T, len(s.data))
	for k, v := range s.data {
		out[k] = v
	}
	return out
}

// Save writes the store with deterministic key order so artifacts stay
// diff-friendly; entries remain addressable by their original key.
func (s *JSONMap[T]) Save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := encodeOrdered(s.data)
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, raw, 0o644)
}

func (s *JSONMap[T]) Path() string { return s.path }
