package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"nlqlineage/internal/model"
)

// Ledger 是只追加的 JSON 事件账本，版本坐标在此生成并留下哈希链。
type Ledger struct {
	mu       sync.Mutex
	dir      string
	path     string
	events   []model.Event
	lastHash string
}

// Open 打开（必要时创建）账本目录并重放历史事件重建哈希链。
func Open(dir string) (*Ledger, error) {
	if err := os.MkdirAll(filepath.Join(dir, "snapshots"), 0o755); err != nil {
		return nil, fmt.Errorf("创建账本目录失败: %w", err)
	}
	l := &Ledger{
		dir:      dir,
		path:     filepath.Join(dir, "events.jsonl"),
		lastHash: fmt.Sprintf("%x", sha256.Sum256(nil)),
	}
	if err := l.replay(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Ledger) replay() error {
	data, err := os.ReadFile(l.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取账本失败: %w", err)
	}
	lines := splitLines(data)
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}
		var ev model.Event
		if err := json.Unmarshal(line, &ev); err != nil {
			return fmt.Errorf("账本事件损坏: %w", err)
		}
		want := hashChain(l.lastHash, ev)
		if ev.RevisionHash != want {
			return fmt.Errorf("账本哈希链在事件 %d 处断裂", ev.Index)
		}
		l.events = append(l.events, ev)
		l.lastHash = want
	}
	return nil
}

// Append 追加一条事件并返回带版本坐标的事件。
func (l *Ledger) Append(eventType, lineageID string, payload any) (model.Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	raw, err := json.Marshal(payload)
	if err != nil {
		return model.Event{}, fmt.Errorf("序列化事件负载失败: %w", err)
	}
	var payloadMap map[string]any
	if err := json.Unmarshal(raw, &payloadMap); err != nil {
		return model.Event{}, err
	}
	idx := len(l.events)
	ev := model.Event{
		Index:     idx,
		Type:      eventType,
		LineageID: lineageID,
		Version:   idx + 1,
		Timestamp: time.Now().UTC(),
		Payload:   payloadMap,
	}
	ev.RevisionHash = hashChain(l.lastHash, ev)

	line, err := marshalJSON(ev)
	if err != nil {
		return model.Event{}, err
	}
	line = append(line, '\n')
	if err := appendFile(l.path, line); err != nil {
		return model.Event{}, err
	}
	l.events = append(l.events, ev)
	l.lastHash = ev.RevisionHash
	return ev, nil
}

// Events 返回账本事件的副本。
func (l *Ledger) Events() []model.Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]model.Event, len(l.events))
	copy(out, l.events)
	return out
}

// Dir 返回账本目录。
func (l *Ledger) Dir() string { return l.dir }

// Coord 依据事件与负载内容哈希组装版本坐标。
func Coord(ev model.Event, payload any) (model.VersionCoord, error) {
	contentHash, err := ContentHash(payload)
	if err != nil {
		return model.VersionCoord{}, err
	}
	return model.VersionCoord{
		LineageID:    ev.LineageID,
		Version:      ev.Version,
		ContentHash:  contentHash,
		RevisionHash: ev.RevisionHash,
		EventIndex:   ev.Index,
	}, nil
}

// ContentHash 计算任意负载的确定性 JSON 内容哈希。
func ContentHash(payload any) (string, error) {
	raw, err := marshalJSON(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func hashChain(prev string, ev model.Event) string {
	raw, _ := marshalJSON(struct {
		Prev      string         `json:"prev"`
		Index     int            `json:"index"`
		Type      string         `json:"type"`
		LineageID string         `json:"lineage_id"`
		Version   int            `json:"version"`
		Timestamp time.Time      `json:"timestamp"`
		Payload   map[string]any `json:"payload"`
	}{prev, ev.Index, ev.Type, ev.LineageID, ev.Version, ev.Timestamp, ev.Payload})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func splitLines(data []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i, b := range data {
		if b == '\n' {
			lines = append(lines, data[start:i])
			start = i + 1
		}
	}
	if start < len(data) {
		lines = append(lines, data[start:])
	}
	return lines
}
