package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"summaryrank/internal/model"
)

// RoundRecord 记录一轮的快照位置与输入指纹。
type RoundRecord struct {
	RoundID              string `json:"roundId"`
	SnapshotPath         string `json:"snapshotPath"`
	SnapshotSha256       string `json:"snapshotSha256"`
	InputCanonicalSha256 string `json:"inputCanonicalSha256"`
	FrozenAt             string `json:"frozenAt"`
}

// Event 是状态台账中的不可变事件。
type Event struct {
	At      string `json:"at"`
	Type    string `json:"type"`
	RoundID string `json:"roundId,omitempty"`
	Detail  string `json:"detail"`
}

// State 是 artifacts/state/state.json。
type State struct {
	CurrentRoundID string        `json:"currentRoundId"`
	Rounds         []RoundRecord `json:"rounds"`
	Events         []Event       `json:"events"`
}

// LoadJSON 读取并解析 JSON 文件。
func LoadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// WriteJSON 以缩进格式写入 JSON，并返回其 SHA-256。
func WriteJSON(path string, v any) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", err
	}
	return HashBytes(b), nil
}

// LoadState 读取状态台账，不存在时返回空台账。
func LoadState(path string) (*State, error) {
	st := &State{}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return st, nil
	} else if err != nil {
		return nil, err
	}
	if err := LoadJSON(path, st); err != nil {
		return nil, err
	}
	return st, nil
}

// Save 写回状态台账。
func (s *State) Save(path string) error {
	_, err := WriteJSON(path, s)
	return err
}

// Freeze 构造并落盘一轮冻结快照，同时登记台账。
func (s *State) Freeze(stateDir string, snap model.Snapshot) (RoundRecord, error) {
	inputSha, err := HashJSON(struct {
		WeightProfile model.WeightProfile `json:"weightProfile"`
		Metrics       []model.Metric      `json:"metrics"`
		Paragraphs    []model.Paragraph   `json:"paragraphs"`
		Locks         []model.Lock        `json:"locks"`
	}{
		WeightProfile: snap.WeightProfile,
		Metrics:       snap.Metrics,
		Paragraphs:    snap.Paragraphs,
		Locks:         snap.Locks,
	})
	if err != nil {
		return RoundRecord{}, err
	}
	snap.InputCanonicalSha256 = inputSha

	relPath := filepath.Join("snapshots", snap.RoundID+".json")
	absPath := filepath.Join(stateDir, relPath)
	snapSha, err := WriteJSON(absPath, snap)
	if err != nil {
		return RoundRecord{}, err
	}

	rec := RoundRecord{
		RoundID:              snap.RoundID,
		SnapshotPath:         relPath,
		SnapshotSha256:       snapSha,
		InputCanonicalSha256: inputSha,
		FrozenAt:             snap.FrozenAt,
	}
	s.Rounds = append(s.Rounds, rec)
	s.CurrentRoundID = snap.RoundID
	return rec, nil
}

// LoadSnapshot 按轮次读取冻结快照。
func (s *State) LoadSnapshot(stateDir, roundID string) (model.Snapshot, error) {
	var snap model.Snapshot
	for _, rec := range s.Rounds {
		if rec.RoundID == roundID {
			err := LoadJSON(filepath.Join(stateDir, rec.SnapshotPath), &snap)
			return snap, err
		}
	}
	return snap, fmt.Errorf("round %q not found in state", roundID)
}

// Rollback 把当前指针恢复到指定冻结轮次。
func (s *State) Rollback(roundID, at string) (RoundRecord, error) {
	for _, rec := range s.Rounds {
		if rec.RoundID == roundID {
			s.CurrentRoundID = roundID
			s.Events = append(s.Events, Event{
				At:      at,
				Type:    "rollback",
				RoundID: roundID,
				Detail: fmt.Sprintf(
					"current pointer restored to frozen snapshot %q (inputSha=%s)",
					roundID, Short(rec.InputCanonicalSha256)),
			})
			return rec, nil
		}
	}
	return RoundRecord{}, fmt.Errorf("cannot rollback: round %q not found", roundID)
}
