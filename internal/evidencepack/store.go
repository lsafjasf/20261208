package evidencepack

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrExists means a package or export with the same identity was already
// persisted. Stores never overwrite an existing artifact.
var ErrExists = errors.New("evidence artifact already exists")

// Store persists immutable packages plus separate, append-only ledgers.
type Store struct {
	root string
}

// OpenStore prepares a store rooted at dir, creating the layout on first use.
func OpenStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("store root is empty")
	}
	for _, sub := range []string{"packages", "exports", "ledgers"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{root: dir}, nil
}

// Root returns the store base directory.
func (s *Store) Root() string { return s.root }

func (s *Store) packageDir(id string) string {
	return filepath.Join(s.root, "packages", id)
}

func (s *Store) exportDir(id string) string {
	return filepath.Join(s.root, "exports", id)
}

func (s *Store) ledgerPath(name string) string {
	return filepath.Join(s.root, "ledgers", name)
}

// writeFileExclusive creates path only if it does not exist, fsyncs its
// parent directory, then marks the file read-only. It cannot overwrite.
func writeFileExclusive(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	flag := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	f, err := os.OpenFile(path, flag, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%w: %s", ErrExists, path)
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(path, 0o444); err != nil {
		return err
	}
	return syncDir(dir)
}

func writeJSONExclusive(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFileExclusive(path, data)
}

// FileEntry captures one regular file's hash and mode for later comparison.
type FileEntry struct {
	Hash string `json:"hash"`
	Mode uint32 `json:"mode"`
	Size int64  `json:"size"`
}

// Snapshot lists every regular file under dir keyed by its relative path.
func Snapshot(dir string) (map[string]FileEntry, error) {
	out := map[string]FileEntry{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = FileEntry{
			Hash: hashBytes(data),
			Mode: uint32(info.Mode().Perm()),
			Size: info.Size(),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// artifactRelPath is where one artifact's payload lives inside a package.
func artifactRelPath(art Artifact) string {
	return filepath.ToSlash(filepath.Join("artifacts", string(art.Kind), art.ID+".bin"))
}

// Save persists a built package. Re-saving the same ID returns ErrExists and
// leaves the original package untouched instead of overwriting it.
func (s *Store) Save(pkg *Package) error {
	if pkg == nil || pkg.ID == "" {
		return errors.New("invalid package")
	}
	dir := s.packageDir(pkg.ID)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%w: 证据包 %s", ErrExists, pkg.ID)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	files := map[string]string{}
	for i := range pkg.Artifacts {
		art := pkg.Artifacts[i]
		rel := artifactRelPath(art)
		if err := writeFileExclusive(filepath.Join(dir, rel), art.Content); err != nil {
			return err
		}
		files[rel] = hashBytes(art.Content)
	}

	manifest := *pkg
	manifest.Files = files
	if err := writeJSONExclusive(filepath.Join(dir, "checks.json"), manifest.Checks); err != nil {
		return err
	}
	if err := writeJSONExclusive(filepath.Join(dir, "gaps.json"), manifest.Gaps); err != nil {
		return err
	}
	if err := writeJSONExclusive(filepath.Join(dir, "query_manifest.json"), manifest.QueryRepro); err != nil {
		return err
	}
	if err := writeJSONExclusive(filepath.Join(dir, "package.json"), &manifest); err != nil {
		return err
	}

	pkg.Files = files
	return syncDir(dir)
}

// Get loads a package manifest by ID.
func (s *Store) Get(id string) (*Package, error) {
	data, err := os.ReadFile(filepath.Join(s.packageDir(id), "package.json"))
	if err != nil {
		return nil, err
	}
	var pkg Package
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}
	return &pkg, nil
}

// Has reports whether a package directory already exists.
func (s *Store) Has(id string) bool {
	_, err := os.Stat(s.packageDir(id))
	return err == nil
}
