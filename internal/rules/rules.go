// Package rules defines versioned isolation policies. A rule version is the
// single source of truth for which problem rows are quarantined (and thus
// eligible for repair + failed-only retry) versus terminally rejected.
package rules

import (
	"encoding/json"
	"os"

	"github.com/lsafjasf/20261208/internal/model"
)

// RuleSet is one pinned rule version.
type RuleSet struct {
	Version        string            `json:"rule_version"`
	Description    string            `json:"description,omitempty"`
	PrimaryKey     string            `json:"primary_key"`
	RequiredFields []string          `json:"required_fields"`
	Isolate        []model.IssueKind `json:"isolate"`
	Reject         []model.IssueKind `json:"reject,omitempty"`
}

// LoadFile reads a rule set JSON file.
func LoadFile(path string) (*RuleSet, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse decodes a rule set and applies defaults.
func Parse(data []byte) (*RuleSet, error) {
	var rs RuleSet
	if err := json.Unmarshal(data, &rs); err != nil {
		return nil, err
	}
	if rs.PrimaryKey == "" {
		rs.PrimaryKey = "id"
	}
	if len(rs.RequiredFields) == 0 {
		rs.RequiredFields = []string{rs.PrimaryKey}
	}
	if len(rs.Isolate) == 0 && len(rs.Reject) == 0 {
		rs.Isolate = []model.IssueKind{
			model.IssueEncoding,
			model.IssueDuplicatePK,
			model.IssueMissingField,
			model.IssueFieldCount,
			model.IssueInvalidKey,
		}
	}
	return &rs, nil
}

// DefaultV1 is the pinned policy used by the demo batch: every known row
// problem is isolated with its original bytes and can be repaired/retried.
func DefaultV1() *RuleSet {
	return &RuleSet{
		Version:        "rules-20261208-v1",
		PrimaryKey:     "id",
		RequiredFields: []string{"id", "name"},
		Isolate: []model.IssueKind{
			model.IssueEncoding,
			model.IssueDuplicatePK,
			model.IssueMissingField,
			model.IssueFieldCount,
			model.IssueInvalidKey,
		},
	}
}

// DefaultV2 is a stricter policy used to prove that the rule version drives
// isolation: duplicate primary keys are terminal rejects under v2, while
// encoding failures remain isolated with raw bytes preserved.
func DefaultV2() *RuleSet {
	rs := DefaultV1()
	rs.Version = "rules-20261208-v2"
	rs.Description = "stricter policy: duplicate primary keys are rejected, not repaired"
	rs.Isolate = []model.IssueKind{
		model.IssueEncoding,
		model.IssueMissingField,
		model.IssueFieldCount,
		model.IssueInvalidKey,
	}
	rs.Reject = []model.IssueKind{model.IssueDuplicatePK}
	return rs
}

// Decision returns the disposition for an issue kind. Unknown kinds default
// to quarantine so a row is never silently dropped.
func (r *RuleSet) Decision(kind model.IssueKind) model.Decision {
	for _, k := range r.Reject {
		if k == kind {
			return model.DecisionReject
		}
	}
	for _, k := range r.Isolate {
		if k == kind {
			return model.DecisionQuarantine
		}
	}
	return model.DecisionQuarantine
}

// Index returns the column index of a header column, or -1.
func Index(header []string, col string) int {
	for i, h := range header {
		if h == col {
			return i
		}
	}
	return -1
}
