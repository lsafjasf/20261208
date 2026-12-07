// Package ledger keeps imputation outputs in strictly separated version
// tables. Each method generation gets its own JSON file; upgrading a method
// never rewrites or merges older estimates, it only adds a new table and
// marks the previous one as superseded. Acceptance decisions and rollback
// checkpoints are persisted alongside the tables.
package ledger

import (
	"fmt"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"blockimpute/impute"
	"blockimpute/store"
)

// Version statuses.
const (
	StatusActive     = "active"
	StatusSuperseded = "superseded"
	StatusRolledBack = "rolled_back"
)

// Version is one immutable estimate table produced by one method generation.
type Version struct {
	VersionID  string            `json:"version_id"`
	MetricID   string            `json:"metric_id"`
	Method     string            `json:"method"`
	MethodVer  string            `json:"method_version"`
	CreatedAt  time.Time         `json:"created_at"`
	Supersedes string            `json:"supersedes,omitempty"`
	Status     string            `json:"status"`
	Estimates  []impute.Estimate `json:"estimates"`
}

// Acceptance is the persisted decision recorded for one estimate.
type Acceptance struct {
	EstimateID string    `json:"estimate_id"`
	VersionID  string    `json:"version_id"`
	Method     string    `json:"method"`
	MethodVer  string    `json:"method_version"`
	Position   int       `json:"position"`
	Decision   string    `json:"decision"`
	AcceptedAt time.Time `json:"accepted_at"`
	Note       string    `json:"note,omitempty"`
}

type index struct {
	MetricID      string   `json:"metric_id"`
	VersionOrder  []string `json:"version_order"`
	ActiveVersion string   `json:"active_version"`
}

// Ledger is the file-backed collection of estimate versions for one metric.
type Ledger struct {
	mu       sync.Mutex
	dir      string
	metricID string
	order    []string
	versions map[string]*Version
	active   string
}

// OpenOrInit loads a ledger from dir, creating an empty one if absent.
func OpenOrInit(dir, metricID string) (*Ledger, error) {
	if err := store.EnsureDir(dir); err != nil {
		return nil, err
	}
	l := &Ledger{dir: dir, metricID: metricID, versions: map[string]*Version{}}
	var idx index
	if err := store.ReadJSON(l.indexPath(), &idx); err == nil {
		l.order = idx.VersionOrder
		l.active = idx.ActiveVersion
		for _, id := range l.order {
			v := &Version{}
			if err := store.ReadJSON(l.versionPath(id), v); err != nil {
				return nil, fmt.Errorf("ledger: load %s: %w", id, err)
			}
			l.versions[id] = v
		}
	}
	return l, nil
}

func (l *Ledger) indexPath() string { return filepath.Join(l.dir, "index.json") }
func (l *Ledger) versionPath(id string) string {
	return filepath.Join(l.dir, "estimates", id+".json")
}

// AcceptancesPath is the JSON file holding every acceptance decision.
func (l *Ledger) AcceptancesPath() string { return filepath.Join(l.dir, "acceptances.json") }

// CheckpointsDir holds one JSON file per rollback checkpoint.
func (l *Ledger) CheckpointsDir() string { return filepath.Join(l.dir, "checkpoints") }

func (l *Ledger) saveIndex() error {
	return store.WriteJSON(l.indexPath(), index{
		MetricID:      l.metricID,
		VersionOrder:  l.order,
		ActiveVersion: l.active,
	})
}

// ActiveVersion returns the currently effective estimate table.
func (l *Ledger) ActiveVersion() *Version {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active == "" {
		return nil
	}
	return l.versions[l.active]
}

// Version looks up one estimate table by id.
func (l *Ledger) Version(id string) (*Version, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.versions[id]
	return v, ok
}

// AddVersion stores a new estimate table. The previously active table is
// marked superseded but its rows, method name and version are left untouched.
func (l *Ledger) AddVersion(m impute.Method, estimates []impute.Estimate, at time.Time) (*Version, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	next := len(l.order) + 1
	versionID := fmt.Sprintf("ledger-v%d", next)
	if _, exists := l.versions[versionID]; exists {
		return nil, fmt.Errorf("ledger: version %s already exists", versionID)
	}
	v := &Version{
		VersionID: versionID,
		MetricID:  l.metricID,
		Method:    m.Name(),
		MethodVer: m.Version(),
		CreatedAt: at.UTC(),
		Status:    StatusActive,
		Estimates: append([]impute.Estimate(nil), estimates...),
	}
	if l.active != "" {
		prev := l.versions[l.active]
		prev.Status = StatusSuperseded
		v.Supersedes = prev.VersionID
		for i := range prev.Estimates {
			if prev.Estimates[i].Status == impute.StatusAccepted {
				prev.Estimates[i].Status = impute.StatusSuperseded
			}
		}
		if err := store.WriteJSON(l.versionPath(prev.VersionID), prev); err != nil {
			return nil, err
		}
	}
	if err := store.WriteJSON(l.versionPath(versionID), v); err != nil {
		return nil, err
	}
	l.versions[versionID] = v
	l.order = append(l.order, versionID)
	l.active = versionID
	if err := l.saveIndex(); err != nil {
		return nil, err
	}
	return v, nil
}

// AcceptAll accepts every candidate estimate of one version, persisting one
// acceptance record per estimate. Already-decided estimates are skipped.
func (l *Ledger) AcceptAll(versionID, note string, at time.Time) ([]Acceptance, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	v, ok := l.versions[versionID]
	if !ok {
		return nil, fmt.Errorf("ledger: unknown version %s", versionID)
	}
	records := l.loadAcceptances()
	decided := map[string]bool{}
	for _, rec := range records {
		decided[rec.EstimateID] = true
	}
	for i := range v.Estimates {
		e := &v.Estimates[i]
		if decided[e.ID] || e.Status != impute.StatusCandidate {
			continue
		}
		e.Status = impute.StatusAccepted
		records = append(records, Acceptance{
			EstimateID: e.ID,
			VersionID:  versionID,
			Method:     e.Method,
			MethodVer:  e.MethodVer,
			Position:   e.Position,
			Decision:   impute.StatusAccepted,
			AcceptedAt: at.UTC(),
			Note:       note,
		})
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].AcceptedAt.Equal(records[j].AcceptedAt) {
			return records[i].EstimateID < records[j].EstimateID
		}
		return records[i].AcceptedAt.Before(records[j].AcceptedAt)
	})
	if err := store.WriteJSON(l.versionPath(versionID), v); err != nil {
		return nil, err
	}
	if err := store.WriteJSON(l.AcceptancesPath(), records); err != nil {
		return nil, err
	}
	return records, nil
}

func (l *Ledger) loadAcceptances() []Acceptance {
	var records []Acceptance
	if err := store.ReadJSON(l.AcceptancesPath(), &records); err != nil {
		return []Acceptance{}
	}
	return records
}

// Acceptances returns all persisted acceptance decisions, newest last.
func (l *Ledger) Acceptances() []Acceptance {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.loadAcceptances()
}
