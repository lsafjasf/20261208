package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// AttachmentManifestRevision 保留附件清单的一次版本快照。
// 附件版本替换后，旧引用在台账中保留，清单里也能追溯替换前后的状态。
type AttachmentManifestRevision struct {
	Revision    int             `json:"revision"`
	Reason      string          `json:"reason"`
	RecordedAt  time.Time       `json:"recordedAt"`
	Attachments []ManifestEntry `json:"attachments"`
}

type ManifestEntry struct {
	AttachmentID       string   `json:"attachmentId"`
	Name               string   `json:"name"`
	CurrentVersion     string   `json:"currentVersion"`
	SupersededVersions []string `json:"supersededVersions"`
}

type attachmentManifestFile struct {
	Revisions []AttachmentManifestRevision `json:"revisions"`
}

// LoadAttachmentManifest 读取附件清单版本；不存在时返回空版本列表。
func (s *Store) LoadAttachmentManifest() ([]AttachmentManifestRevision, error) {
	var file attachmentManifestFile
	if err := readJSON(s.AttachmentManifestPath(), &file); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return []AttachmentManifestRevision{}, nil
		}
		return nil, err
	}
	return file.Revisions, nil
}

// AppendAttachmentManifest 追加一次附件清单版本，revision 自动递增。
func (s *Store) AppendAttachmentManifest(revision AttachmentManifestRevision) ([]AttachmentManifestRevision, error) {
	revisions, err := s.LoadAttachmentManifest()
	if err != nil {
		return nil, err
	}
	revision.Revision = len(revisions) + 1
	revisions = append(revisions, revision)
	if err := writeJSON(s.AttachmentManifestPath(), attachmentManifestFile{Revisions: revisions}); err != nil {
		return nil, err
	}
	return revisions, nil
}

// SignOffRecord 是落盘的单次签核依据文件内容。
type SignOffRecord struct {
	ID        string    `json:"id"`
	MetricID  string    `json:"metricId"`
	Owner     string    `json:"owner"`
	Decision  string    `json:"decision"`
	Reason    string    `json:"reason"`
	BasisRefs []string  `json:"basisRefs"`
	Confirmed bool      `json:"confirmed"`
	CreatedAt time.Time `json:"createdAt"`
}

// LoadSignOffs 读取签核目录下的每次签核依据，按文件名排序。
func (s *Store) LoadSignOffs() ([]SignOffRecord, error) {
	entries, err := os.ReadDir(s.SignOffDir())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return []SignOffRecord{}, nil
		}
		return nil, err
	}
	records := []SignOffRecord{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var record SignOffRecord
		if err := readJSON(filepath.Join(s.SignOffDir(), entry.Name()), &record); err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

// SaveSignOff 把一次签核依据单独写成 JSON 文件，文件名即签核 ID。
func (s *Store) SaveSignOff(record SignOffRecord) error {
	name := record.ID
	if name == "" {
		return errors.New("签核记录缺少 ID")
	}
	return writeJSON(filepath.Join(s.SignOffDir(), name+".json"), record)
}

// Marshal 仅用于测试或外部工具复用统一的 JSON 编码风格。
func Marshal(value any) ([]byte, error) {
	return json.MarshalIndent(value, "", "  ")
}
