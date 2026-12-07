package artifact

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func WriteJSON(path string, value any) error {
	directory := filepath.Dir(path)
	if directory != "." && directory != "" {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return fmt.Errorf("create output directory %q: %w", directory, err)
		}
	}

	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	data = append(data, '\n')

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write temporary JSON %q: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace JSON %q: %w", path, err)
	}
	return nil
}

func WriteFiles(directory string, files map[string]any) ([]string, error) {
	paths := make([]string, 0, len(files))
	for name, value := range files {
		path := filepath.Join(directory, name)
		if err := WriteJSON(path, value); err != nil {
			return paths, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}
