package governance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"synthgov/internal/datagen"
)

// QuarantineEntry 记录一次追溯隔离动作。
type QuarantineEntry struct {
	PurgedSampleID   string    `json:"purgedSampleId"`
	QuarantinedAt    time.Time `json:"quarantinedAt"`
	Reason           string    `json:"reason"`
	DerivedRecordIDs []string  `json:"derivedRecordIds"`
	BatchIDs         []string  `json:"batchIds"`
}

// Ledger 是隔离清单的 JSON 持久化账本。
type Ledger struct {
	path    string
	Entries []QuarantineEntry `json:"entries"`
}

// LoadLedger 从 JSON 文件读取隔离清单；文件不存在时返回空账本。
func LoadLedger(path string) (*Ledger, error) {
	l := &Ledger{path: path, Entries: []QuarantineEntry{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取隔离清单: %w", err)
	}
	if err := json.Unmarshal(data, l); err != nil {
		return nil, fmt.Errorf("解析隔离清单: %w", err)
	}
	l.path = path
	return l, nil
}

// PurgeSample 清除一个真实样本，并按 DerivedFrom 血缘追溯：
// 所有派生合成记录及其所属批次一并进入隔离清单。
func (l *Ledger) PurgeSample(sampleID string, batches []datagen.Batch, now time.Time) QuarantineEntry {
	entry := QuarantineEntry{
		PurgedSampleID: sampleID,
		QuarantinedAt:  now.UTC(),
		Reason:         "真实样本被清除，追溯隔离全部派生内容",
	}
	batchSeen := map[string]struct{}{}
	for _, b := range batches {
		for _, rec := range b.Records {
			if rec.DerivedFrom == sampleID {
				entry.DerivedRecordIDs = append(entry.DerivedRecordIDs, rec.ID)
				batchSeen[b.ID] = struct{}{}
			}
		}
	}
	for id := range batchSeen {
		entry.BatchIDs = append(entry.BatchIDs, id)
	}
	l.Entries = append(l.Entries, entry)
	return entry
}

// IsBatchQuarantined 判断批次是否因任何已清除样本而被隔离。
func (l *Ledger) IsBatchQuarantined(batchID string) bool {
	for _, e := range l.Entries {
		for _, id := range e.BatchIDs {
			if id == batchID {
				return true
			}
		}
	}
	return false
}

// Save 将隔离清单原子写入 JSON 文件。
func (l *Ledger) Save() error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	tmp := l.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, l.path)
}
