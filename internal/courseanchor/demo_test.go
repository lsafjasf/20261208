package courseanchor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemoWritesAuditableArtifacts(t *testing.T) {
	outDir := t.TempDir()
	pkg, err := Demo(outDir, true)
	if err != nil {
		t.Fatalf("demo: %v", err)
	}
	required := []string{
		"course.json",
		"candidates.json",
		"anchor-report.json",
		"reviews.json",
		"current.json",
		"comparison.md",
		"comparison.html",
		"review-template-standard.json",
	}
	for _, name := range required {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	versionFile := filepath.Join(outDir, "versions", pkg.Version.VersionID+".json")
	if _, err := os.Stat(versionFile); err != nil {
		t.Fatalf("missing version: %v", err)
	}

	var reviews []Review
	if err := ReadJSON(filepath.Join(outDir, "reviews.json"), &reviews); err != nil {
		t.Fatalf("read reviews: %v", err)
	}
	if len(reviews) != 2 {
		t.Fatalf("reviews = %d", len(reviews))
	}
	if reviews[0].Status != ReviewReturnedForProofread || reviews[0].Complete {
		t.Fatalf("beginner review should be returned: %+v", reviews[0])
	}
	if reviews[1].Status != ReviewApproved || !reviews[1].Complete {
		t.Fatalf("standard review should be approved: %+v", reviews[1])
	}
	if reviews[1].VersionID == nil || *reviews[1].VersionID != pkg.Version.VersionID {
		t.Fatal("approved review does not point at saved version")
	}

	comparison, err := os.ReadFile(filepath.Join(outDir, "comparison.md"))
	if err != nil {
		t.Fatalf("read comparison: %v", err)
	}
	md := string(comparison)
	if !strings.Contains(md, "原版（锁定片段）") || !strings.Contains(md, "改写版（入门级）") {
		t.Fatal("markdown is not side by side")
	}
	for _, segment := range pkg.Course.Segments {
		if !strings.Contains(md, segment.Text) {
			t.Fatalf("markdown lost original segment %s", segment.ID)
		}
	}

	htmlBytes, err := os.ReadFile(filepath.Join(outDir, "comparison.html"))
	if err != nil {
		t.Fatalf("read html: %v", err)
	}
	if got := strings.Count(string(htmlBytes), `<div class="pair">`); got != 15 {
		t.Fatalf("html pair count = %d, want 15", got)
	}
}

func TestDemoIsDeterministic(t *testing.T) {
	outDir := t.TempDir()
	first, err := Demo(outDir, true)
	if err != nil {
		t.Fatalf("first demo: %v", err)
	}
	second, err := Demo(outDir, false)
	if err != nil {
		t.Fatalf("second demo: %v", err)
	}
	if first.Course.LockSHA256 != second.Course.LockSHA256 {
		t.Fatal("course lock changed between runs")
	}
	if first.Version.VersionID != second.Version.VersionID || first.Version.ContentSHA256 != second.Version.ContentSHA256 {
		t.Fatal("version identity changed between runs")
	}
}
