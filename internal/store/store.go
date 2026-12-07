package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"emergencyroute/internal/domain"
)

// ErrNotFound 表示没有任何版本记录。
var ErrNotFound = errors.New("no plan versions found")

// Store 把方案版本以只追加方式持久化到单个 JSON 文件。
// 旧版本永不被覆盖：新推荐、失效标记、人工确认都追加为新记录。
type Store struct {
	path string
}

func New(path string) *Store {
	return &Store{path: path}
}

type fileFormat struct {
	Versions []domain.PlanVersion `json:"versions"`
}

// Load 读取全部版本；文件不存在时返回空切片。
func (s *Store) Load() ([]domain.PlanVersion, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	var file fileFormat
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	return file.Versions, nil
}

// Append 追加一条新版本，先写临时文件再 rename，保证整文件原子替换。
func (s *Store) Append(version domain.PlanVersion) error {
	versions, err := s.Load()
	if err != nil {
		return err
	}

	nextSeq := int64(1)
	if len(versions) > 0 {
		nextSeq = versions[len(versions)-1].Seq + 1
	}
	version.Seq = nextSeq
	versions = append(versions, version)

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(fileFormat{Versions: versions}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Replay 回放版本流，得到每个方案的当前状态。
func Replay(versions []domain.PlanVersion) map[string]domain.PlanState {
	states := make(map[string]domain.PlanState)
	for _, version := range versions {
		states[version.PlanID] = domain.PlanState{
			PlanID:      version.PlanID,
			PlanVersion: version.PlanVersion,
			Status:      version.Status,
			Latest:      version,
		}
	}
	return states
}

// NextPlanVersion 返回某方案下一个版本号，从 1 开始。
func NextPlanVersion(versions []domain.PlanVersion, planID string) int {
	next := 1
	for _, version := range versions {
		if version.PlanID == planID && version.PlanVersion >= next {
			next = version.PlanVersion + 1
		}
	}
	return next
}
