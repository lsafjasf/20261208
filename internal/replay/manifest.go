package replay

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"

	"dstdayledger/internal/model"
)

type ManifestFile struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
	Exists bool   `json:"exists"`
}

type ManifestSummary struct {
	VersionID string           `json:"version_id"`
	Trigger   string           `json:"trigger"`
	Timezone  string           `json:"timezone"`
	Days      []model.DayTotal `json:"days"`
}

type Manifest struct {
	SchemaVersion   string            `json:"schema_version"`
	GeneratedAt     string            `json:"generated_at"`
	GoModuleVersion string            `json:"go_module_version"`
	OriginalCount   int               `json:"original_coordinate_count"`
	RevisionCount   int               `json:"revision_count"`
	Files           []ManifestFile    `json:"files"`
	Summaries       []ManifestSummary `json:"summaries"`
}

func buildManifest(generatedAt time.Time, outDir string, files []string, original model.CoordinateDocument,
	revisions model.RevisionDocument, summaries ...*model.SummaryVersion) Manifest {
	manifestFiles := make([]ManifestFile, 0, len(files))
	for _, path := range files {
		entry := ManifestFile{Path: relativePath(outDir, path)}
		data, err := os.ReadFile(path)
		if err == nil {
			entry.Exists = true
			entry.Bytes = int64(len(data))
			sum := sha256.Sum256(data)
			entry.SHA256 = hex.EncodeToString(sum[:])
		}
		manifestFiles = append(manifestFiles, entry)
	}

	manifestSummaries := make([]ManifestSummary, 0, len(summaries))
	for _, summary := range summaries {
		manifestSummaries = append(manifestSummaries, ManifestSummary{
			VersionID: summary.VersionID,
			Trigger:   summary.Trigger,
			Timezone:  summary.Calendar.Timezone,
			Days:      summary.Days,
		})
	}

	return Manifest{
		SchemaVersion:   model.SchemaVersion + "/manifest",
		GeneratedAt:     generatedAt.UTC().Format(time.RFC3339),
		GoModuleVersion: "1.24",
		OriginalCount:   original.CoordinateCount,
		RevisionCount:   revisions.SequenceCount,
		Files:           manifestFiles,
		Summaries:       manifestSummaries,
	}
}

func relativePath(outDir, path string) string {
	rel, err := filepath.Rel(outDir, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}
