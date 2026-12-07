package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Store struct {
	Root string
}

func NewStore(root string) *Store {
	return &Store{Root: root}
}

func (s *Store) StatePath() string {
	return filepath.Join(s.Root, "state.json")
}

func (s *Store) DayPath(date string) string {
	return filepath.Join(s.Root, "days", date+".json")
}

func (s *Store) Ensure(defaultCapacity int) (*State, error) {
	if defaultCapacity <= 0 {
		defaultCapacity = 60
	}
	if state, ok, err := s.LoadState(); err != nil {
		return nil, err
	} else if ok {
		return state, nil
	}
	state := &State{
		Version:                1,
		DefaultCapacityMinutes: defaultCapacity,
		CreatedAt:              time.Now().UTC(),
		Courses:                []Course{},
		Cards:                  []Card{},
		Tasks:                  []Task{},
		Events:                 []ReviewEvent{},
	}
	if err := s.SaveState(state); err != nil {
		return nil, err
	}
	return state, nil
}

func (s *Store) LoadState() (*State, bool, error) {
	var state State
	ok, err := readJSON(s.StatePath(), &state)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, nil
	}
	if state.Version == 0 {
		state.Version = 1
	}
	if state.DefaultCapacityMinutes <= 0 {
		state.DefaultCapacityMinutes = 60
	}
	normalizeState(&state)
	return &state, true, nil
}

func (s *Store) SaveState(state *State) error {
	normalizeState(state)
	return writeJSON(s.StatePath(), state)
}

func (s *Store) LoadDay(date string) (*DailyPlan, bool, error) {
	if !IsDate(date) {
		return nil, false, fmt.Errorf("invalid date %q", date)
	}
	var plan DailyPlan
	ok, err := readJSON(s.DayPath(date), &plan)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, nil
	}
	if plan.Date == "" {
		plan.Date = date
	}
	normalizePlan(&plan)
	return &plan, true, nil
}

func (s *Store) SaveDay(plan *DailyPlan) error {
	if !IsDate(plan.Date) {
		return fmt.Errorf("invalid plan date %q", plan.Date)
	}
	normalizePlan(plan)
	return writeJSON(s.DayPath(plan.Date), plan)
}

func (s *Store) ListDays() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.Root, "days"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	dates := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		date := strings.TrimSuffix(entry.Name(), ".json")
		if IsDate(date) {
			dates = append(dates, date)
		}
	}
	sort.Strings(dates)
	return dates, nil
}

func (s *Store) Reset(defaultCapacity int) error {
	if defaultCapacity <= 0 {
		defaultCapacity = 60
	}
	if err := os.RemoveAll(filepath.Join(s.Root, "days")); err != nil {
		return err
	}
	if err := os.Remove(s.StatePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	state := &State{
		Version:                1,
		DefaultCapacityMinutes: defaultCapacity,
		CreatedAt:              time.Now().UTC(),
		Courses:                []Course{},
		Cards:                  []Card{},
		Tasks:                  []Task{},
		Events:                 []ReviewEvent{},
	}
	return s.SaveState(state)
}

func normalizeState(state *State) {
	if state.Courses == nil {
		state.Courses = []Course{}
	}
	if state.Cards == nil {
		state.Cards = []Card{}
	}
	if state.Tasks == nil {
		state.Tasks = []Task{}
	}
	if state.Events == nil {
		state.Events = []ReviewEvent{}
	}
}

func normalizePlan(plan *DailyPlan) {
	if plan.CapacityExtensions == nil {
		plan.CapacityExtensions = []CapacityExtension{}
	}
	if plan.Items == nil {
		plan.Items = []PlanItem{}
	}
	if plan.OverloadReasons == nil {
		plan.OverloadReasons = []string{}
	}
	if plan.Locks == nil {
		plan.Locks = []LockSnapshot{}
	}
	if plan.FrozenTaskIDs == nil {
		plan.FrozenTaskIDs = []string{}
	}
	plan.EffectiveCapacityMinutes = effectiveCapacity(plan)
}

func effectiveCapacity(plan *DailyPlan) int {
	total := plan.BaseCapacityMinutes
	for _, extension := range plan.CapacityExtensions {
		total += extension.Minutes
	}
	return total
}

func readJSON(path string, target any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, target); err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	return true, nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
