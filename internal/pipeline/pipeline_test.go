package pipeline

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"litcompare/internal/matrix"
	"litcompare/internal/mock"
	"litcompare/internal/synonym"
)

func TestEndToEndConflictPreservedPerPaper(t *testing.T) {
	root := filepath.Join("..", "..")
	dict, err := synonym.LoadFile(filepath.Join(root, "testdata", "synonyms.json"))
	if err != nil {
		t.Fatalf("加载同义词典: %v", err)
	}
	server := httptest.NewServer(mock.NewHandler(dict))
	defer server.Close()

	papers, err := LoadPapers(filepath.Join(root, "testdata", "papers"))
	if err != nil {
		t.Fatalf("加载论文: %v", err)
	}
	if len(papers) != 6 {
		t.Fatalf("论文数 = %d，期望 6", len(papers))
	}

	ctx := context.Background()
	items, resultsByPaper, err := Normalize(ctx, mock.NewClient(server.URL), papers)
	if err != nil {
		t.Fatalf("mock 比对: %v", err)
	}
	if len(items) != 6 {
		t.Fatalf("归一化证据数 = %d，期望 6", len(items))
	}

	m := matrix.Build(items)
	conflicts := m.ConflictCells()
	if len(conflicts) != 2 {
		t.Fatalf("冲突单元数 = %d，期望 2", len(conflicts))
	}

	outDir := t.TempDir()
	reviewPath, err := WriteOutputs(outDir, papers, resultsByPaper, m)
	if err != nil {
		t.Fatalf("写输出: %v", err)
	}

	for _, paperID := range []string{"P001", "P002", "P003", "P004", "P005", "P006"} {
		path := filepath.Join(outDir, "papers", paperID+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("缺少按论文输出 %s: %v", path, err)
		}
		content := string(data)
		if !strings.Contains(content, `"snippet_text"`) {
			t.Fatalf("%s 未保留来源片段", paperID)
		}
		if !strings.Contains(content, `"sample_conditions"`) {
			t.Fatalf("%s 未保留样本条件", paperID)
		}
	}

	review, err := os.ReadFile(reviewPath)
	if err != nil {
		t.Fatalf("读综述: %v", err)
	}
	reviewText := string(review)
	for _, want := range []string{
		"高血压患者",
		"2型糖尿病患者",
		"涉及方法（规范名）",
		"不自动取均值",
		"P001", "P002", "P003", "P004",
	} {
		if !strings.Contains(reviewText, want) {
			t.Fatalf("综述缺少 %q", want)
		}
	}
	if strings.Contains(reviewText, "平均结论") || strings.Contains(reviewText, "一致答案") {
		t.Fatal("综述不得生成均值化的一致答案")
	}

	matrixData, err := os.ReadFile(filepath.Join(outDir, "matrix.json"))
	if err != nil {
		t.Fatalf("读矩阵: %v", err)
	}
	if !strings.Contains(string(matrixData), `"status": "conflict"`) {
		t.Fatal("matrix.json 未保留 conflict 状态")
	}
}

func TestValidateRejectsDanglingSnippet(t *testing.T) {
	dir := t.TempDir()
	bad := `{
	  "paper_id": "PX",
	  "title": "t",
	  "snippets": [],
	  "evidence": [{
	    "evidence_id": "PX-E1", "snippet_id": "missing",
	    "object_raw": "o", "method_raw": "m",
	    "direction": "positive", "conclusion": "c",
	    "sample_conditions": {"n": 1}
	  }]
	}`
	if err := os.WriteFile(filepath.Join(dir, "px.json"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPapers(dir); err == nil {
		t.Fatal("引用不存在片段的论文应校验失败")
	}
}
