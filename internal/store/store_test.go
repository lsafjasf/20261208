package store

import (
	"path/filepath"
	"testing"
	"time"

	"questionclusters/internal/domain"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project.json")
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	project := &domain.Project{
		SchemaVersion: 1,
		ID:            "roundtrip",
		CreatedAt:     at,
		UpdatedAt:     at,
		Threshold:     domain.Threshold{Similarity: 0.4, UpdatedAt: at, Source: "test"},
		Questions: []domain.Question{
			{ID: "q1", CourseID: "c1", ChapterID: "h1", Text: "指针", AskedAt: at},
		},
		ManualNames: map[string]domain.ManualName{
			"sig": {Name: "人工名称", ClusterID: "fc-1", NamedAt: at},
		},
	}

	if err := Save(path, project); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.ID != project.ID || len(loaded.Questions) != 1 {
		t.Fatalf("往返数据不一致: %+v", loaded)
	}
	if loaded.ManualNames["sig"].Name != "人工名称" {
		t.Fatalf("人工命名未保留")
	}
	if !loaded.Questions[0].AskedAt.Equal(at) {
		t.Fatalf("时间字段往返漂移")
	}
}

func TestSaveRejectsBareFilename(t *testing.T) {
	if err := Save(filepath.Join(t.TempDir(), "project.json"), &domain.Project{}); err != nil {
		t.Fatalf("带目录的合法路径不应报错: %v", err)
	}
	if err := Save("project.json", &domain.Project{}); err == nil {
		t.Fatalf("无目录路径应被拒绝，避免临时文件写到意外位置")
	}
}
