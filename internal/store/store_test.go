package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"classroom/internal/domain"
)

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "project.json")
	p := &domain.Project{
		ID: "p1", CreatedAt: time.Now(), UpdatedAt: time.Now(),
		Audio:    domain.Audio{Name: "a.wav", DurationMS: 1234},
		Timeline: domain.Timeline{Locked: true, Ranges: []domain.TimeRange{{ID: "s1", StartMS: 0, EndMS: 100}}},
		Summary: domain.Summary{
			History: []domain.SummaryVersion{{Revision: 1, Source: "mock"}},
			Current: &domain.SummaryVersion{Revision: 2, Source: "mock"},
		},
	}
	if err := Save(path, p); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if got.ID != "p1" || !got.Timeline.Locked {
		t.Fatal("往返后字段丢失")
	}
	if len(got.Summary.History) != 1 || got.Summary.Current.Revision != 2 {
		t.Fatal("旧摘要版本未随 JSON 持久化")
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("期望 ErrNotFound，得到 %v", err)
	}
}
