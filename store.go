package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

// Evidence is classroom evidence attached to a class session.
type Evidence struct {
	ClassID  string `json:"classId"`
	Note     string `json:"note"`
	Recorded string `json:"recordedAt"`
}

// Migration records one legacy reference moved item by item.
type Migration struct {
	PlanID    string `json:"planId"`
	RefKind   string `json:"refKind"`
	RefID     string `json:"refId"`
	FromActID string `json:"fromActivityId"`
	ToActID   string `json:"toActivityId"`
	Migrated  string `json:"migratedAt"`
}

// Confirmation is a teacher's sign-off on a plan revision.
type Confirmation struct {
	PlanID      string `json:"planId"`
	Teacher     string `json:"teacher"`
	ConfirmedAt string `json:"confirmedAt"`
}

// Store is the single JSON file holding evidence, migrations, confirmations.
type Store struct {
	Evidence      []Evidence     `json:"evidence"`
	Migrations    []Migration    `json:"migrations"`
	Confirmations []Confirmation `json:"confirmations"`
}

func loadStore(path string) (*Store, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Store{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", path, err)
	}
	return &s, nil
}

func (s *Store) save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func nowISO() string {
	return time.Now().Format(time.RFC3339)
}
