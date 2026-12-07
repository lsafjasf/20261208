package evidencepack

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// ExportRecord describes one selective export and, crucially, every gap a
// downloader must know about before trusting the conclusion.
type ExportRecord struct {
	ExportID  string    `json:"export_id"`
	PackageID string    `json:"package_id"`
	CreatedAt time.Time `json:"created_at"`
	Included  []Kind    `json:"included"`
	Gaps      []GapItem `json:"gaps"`
	ZipPath   string    `json:"zip_path"`
}

// normalizedKinds sorts, de-duplicates and validates a kind selection.
func normalizedKinds(kinds []Kind) ([]Kind, error) {
	seen := map[Kind]bool{}
	for _, k := range kinds {
		if !k.Valid() {
			return nil, fmt.Errorf("未知证据类型: %q", k)
		}
		seen[k] = true
	}
	out := make([]Kind, 0, len(seen))
	for _, k := range AllKinds() {
		if seen[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

// exportID is deterministic over the package and the selected kinds.
func exportID(pkgID string, included []Kind) (string, error) {
	payload := struct {
		PackageID string `json:"package_id"`
		Included  []Kind `json:"included"`
	}{PackageID: pkgID, Included: included}
	sum, err := canonicalHash(payload)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("export-%s", sum[:12]), nil
}

// findArtifact locates a kind inside a loaded package.
func findArtifact(pkg *Package, kind Kind) *Artifact {
	for i := range pkg.Artifacts {
		if pkg.Artifacts[i].Kind == kind {
			return &pkg.Artifacts[i]
		}
	}
	return nil
}

// Export performs a selective export. The gap list is generated together with
// the package so downloaders see both missing and deliberately omitted items.
// Re-exporting the same selection returns ErrExists without overwriting.
func (s *Store) Export(pkg *Package, kinds []Kind, now time.Time) (*ExportRecord, error) {
	if pkg == nil {
		return nil, errors.New("nil package")
	}
	included, err := normalizedKinds(kinds)
	if err != nil {
		return nil, err
	}
	if len(included) == 0 {
		return nil, errors.New("选择性导出至少需要选择一种证据")
	}

	id, err := exportID(pkg.ID, included)
	if err != nil {
		return nil, err
	}
	dir := s.exportDir(id)
	if _, err := os.Stat(dir); err == nil {
		return nil, fmt.Errorf("%w: 导出 %s", ErrExists, id)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	selected := map[Kind]bool{}
	for _, k := range included {
		selected[k] = true
	}

	var gaps []GapItem
	var entries []struct {
		name string
		data []byte
	}
	for _, k := range AllKinds() {
		switch {
		case !selected[k]:
			gaps = append(gaps, GapItem{
				Kind: k, Name: k.Name(),
				Reason: "选择性导出：未选择该证据类型",
			})
		default:
			art := findArtifact(pkg, k)
			if art == nil {
				gaps = append(gaps, gapFor(pkg, k, "选择性导出：主证据包中缺失该项"))
				continue
			}
			entries = append(entries, struct {
				name string
				data []byte
			}{name: artifactRelPath(*art), data: art.Content})
		}
	}

	record := &ExportRecord{
		ExportID:  id,
		PackageID: pkg.ID,
		CreatedAt: now.UTC(),
		Included:  included,
		Gaps:      gaps,
	}

	gapData, err := canonicalJSON(gaps)
	if err != nil {
		return nil, err
	}
	entries = append(entries, struct {
		name string
		data []byte
	}{name: "gaps.json", data: gapData})

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	zipName := id + ".zip"
	if err := writeZip(filepath.Join(dir, zipName), entries); err != nil {
		return nil, err
	}
	record.ZipPath = filepath.Join(dir, zipName)

	if err := writeJSONExclusive(filepath.Join(dir, "gaps.json"), gaps); err != nil {
		return nil, err
	}
	if err := writeJSONExclusive(filepath.Join(dir, "export.json"), record); err != nil {
		return nil, err
	}
	return record, syncDir(dir)
}

// gapFor reuses the package's recorded gap reason when one exists.
func gapFor(pkg *Package, kind Kind, fallback string) GapItem {
	for _, g := range pkg.Gaps {
		if g.Kind == kind {
			return g
		}
	}
	return GapItem{Kind: kind, Name: kind.Name(), Reason: fallback}
}

// writeZip builds a deterministic archive; entries are sorted by name.
func writeZip(path string, entries []struct {
	name string
	data []byte
}) error {
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%w: %s", ErrExists, path)
		}
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			return err
		}
		if _, err := w.Write(e.data); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := os.Chmod(path, 0o444); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}
