// Package mockstore 用本地 JSON 文件回放图纸标注与历史问答。
// 所有读取都限定在数据目录内（Go 1.24 的 os.Root），不依赖任何外部服务。
package mockstore

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"drawingqa/internal/model"
)

const (
	projectFile    = "project.json"
	archiveFile    = "qa_archive.json"
	annotationsDir = "annotations"
)

// Store 是项目空间的本地 mock 回放器。
type Store struct {
	root       fs.FS
	project    model.Project
	archive    model.QAArchive
	annotCache map[string][]model.Annotation
}

// Open 打开数据目录并载入项目与问答档案。
func Open(dir string) (*Store, error) {
	root, err := openRoot(dir)
	if err != nil {
		return nil, err
	}
	s := &Store{root: root, annotCache: map[string][]model.Annotation{}}
	if err := s.readJSON(projectFile, &s.project); err != nil {
		return nil, fmt.Errorf("读取项目文件: %w", err)
	}
	if err := s.readJSON(archiveFile, &s.archive); err != nil {
		return nil, fmt.Errorf("读取问答档案: %w", err)
	}
	if s.archive.ProjectID != s.project.ID {
		return nil, fmt.Errorf("问答档案项目 %q 与项目空间 %q 不一致", s.archive.ProjectID, s.project.ID)
	}
	return s, nil
}

// Project 返回共享项目空间。
func (s *Store) Project() model.Project { return s.project }

// Archive 返回历史问答档案。
func (s *Store) Archive() model.QAArchive { return s.archive }

// Drawing 按图号查找图纸（不存在返回错误，绝不做近似图号匹配）。
func (s *Store) Drawing(drawingNo string) (model.Drawing, error) {
	for _, d := range s.project.Drawings {
		if d.DrawingNo == drawingNo {
			return d, nil
		}
	}
	return model.Drawing{}, fmt.Errorf("项目 %q 中不存在图号 %q", s.project.ID, drawingNo)
}

func annotationFile(discipline, drawingNo, revision string) string {
	return path.Join(annotationsDir, fmt.Sprintf("%s_%s_%s.json", discipline, drawingNo, revision))
}

// Replay 回放指定 项目/专业/图号/修订 的旧标注快照。
// 四个字段共同限定证据，缺一个都不会命中别的文件。
func (s *Store) Replay(projectID, discipline, drawingNo, revision string) ([]model.Annotation, error) {
	if projectID != s.project.ID {
		return nil, fmt.Errorf("项目隔离: %q 不属于当前项目空间 %q", projectID, s.project.ID)
	}
	key := annotationFile(discipline, drawingNo, revision)
	if cached, ok := s.annotCache[key]; ok {
		return cached, nil
	}
	var got struct {
		ProjectID   string             `json:"projectId"`
		Discipline  string             `json:"discipline"`
		DrawingNo   string             `json:"drawingNo"`
		Revision    string             `json:"revision"`
		Annotations []model.Annotation `json:"annotations"`
	}
	if err := s.readJSON(key, &got); err != nil {
		return nil, fmt.Errorf("回放旧标注 %s: %w", key, err)
	}
	if got.ProjectID != projectID || got.Discipline != discipline ||
		got.DrawingNo != drawingNo || got.Revision != revision {
		return nil, fmt.Errorf("标注文件 %s 的限定字段与请求不符，拒绝复用", key)
	}
	s.annotCache[key] = got.Annotations
	return got.Annotations, nil
}

// Filter 按专业与修订交叉过滤当前项目空间的标注。
// 只做精确三元组匹配，不按图号文本近似复用其他专业/修订的答复。
func (s *Store) Filter(discipline, drawingNo, revision string) ([]model.Annotation, error) {
	if _, err := s.Drawing(drawingNo); err != nil {
		return nil, err
	}
	all, err := s.Replay(s.project.ID, discipline, drawingNo, revision)
	if err != nil {
		return nil, err
	}
	out := make([]model.Annotation, 0, len(all))
	for _, a := range all {
		if a.ProjectID == s.project.ID &&
			a.Discipline == discipline &&
			a.DrawingNo == drawingNo &&
			a.Revision == revision {
			out = append(out, a)
		}
	}
	return out, nil
}

// ScanCurrent 汇总某专业当前修订的全部标注，供跨专业相似性排查。
func (s *Store) ScanCurrent(discipline string) ([]model.Annotation, error) {
	var out []model.Annotation
	for _, d := range s.project.Drawings {
		if d.Discipline != discipline {
			continue
		}
		got, err := s.Filter(discipline, d.DrawingNo, d.CurrentRev)
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return out, nil
}

// SimilarityKey 提取文字的归一化键：去掉最后一个以数字开头的参数，
// 保留构件编号本身。例如“防火门1 乙级，宽 1000mm”与“…宽 1200mm”
// 归为同键，用来识别“看起来相似”的旧标注（仅用于并列追溯，绝不直接采信）。
func SimilarityKey(text string) string {
	text = strings.TrimSpace(text)
	fields := strings.Fields(text)
	for i := len(fields) - 1; i >= 0; i-- {
		if firstRuneIsDigit(fields[i]) {
			fields = fields[:i]
			break
		}
	}
	return strings.TrimSpace(strings.Join(fields, " "))
}

func firstRuneIsDigit(s string) bool {
	for _, r := range s {
		return r >= '0' && r <= '9'
	}
	return false
}

func (s *Store) readJSON(name string, v any) error {
	data, err := fs.ReadFile(s.root, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("解析 %s: %w", name, err)
	}
	return nil
}
