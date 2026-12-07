// Package pipeline orchestrates the full cross-source join audit.
package pipeline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"joinaudit/internal/estimate"
	"joinaudit/internal/guard"
	"joinaudit/internal/ingest"
	"joinaudit/internal/join"
	"joinaudit/internal/model"
	"joinaudit/internal/profile"
	"joinaudit/internal/report"
	"joinaudit/internal/store"
)

// Options parameterizes one audit run.
type Options struct {
	Root          string
	LeftID        string
	RightID       string
	Role          string
	Mode          string
	MultiplierCap float64
	Tolerance     float64
}

// Outcome is everything the CLI needs to print and persist.
type Outcome struct {
	JoinID   string
	Estimate estimate.Estimate
	Diff     report.Diff
	Samples  []report.Sample
	Decision guard.Decision
	OutDir   string
}

// Run executes the audit pipeline end to end.
func Run(opts Options) (*Outcome, error) {
	if opts.Mode == "" {
		opts.Mode = "left"
	}

	sources, err := store.Open[model.Source](filepath.Join(opts.Root, "config", "sources.json"))
	if err != nil {
		return nil, err
	}
	leftSrc, err := sources.Get(opts.LeftID)
	if err != nil {
		return nil, err
	}
	rightSrc, err := sources.Get(opts.RightID)
	if err != nil {
		return nil, err
	}

	leftRaw, err := ingest.Load(opts.Root, leftSrc)
	if err != nil {
		return nil, err
	}
	rightRaw, err := ingest.Load(opts.Root, rightSrc)
	if err != nil {
		return nil, err
	}

	grants, err := loadGrants(opts.Root, opts.Role)
	if err != nil {
		return nil, err
	}
	leftRecs := applyGrants(leftRaw, grants)
	rightRecs := applyGrants(rightRaw, grants)

	lp := profile.Build(leftSrc.ID, keysOf(leftRaw))
	rp := profile.Build(rightSrc.ID, keysOf(rightRaw))

	eo := estimate.DefaultOptions()
	eo.Mode = opts.Mode
	if opts.Tolerance > 0 {
		eo.Tolerance = opts.Tolerance
	}
	if opts.MultiplierCap > 0 {
		eo.MultiplierCap = opts.MultiplierCap
	}
	est := estimate.Build(lp, rp, eo)

	exceptions, err := store.Open[model.ExceptionRule](filepath.Join(opts.Root, "config", "exceptions.json"))
	if err != nil {
		return nil, err
	}
	res := join.Run(leftRecs, rightRecs, exceptions.All(), opts.Mode)

	joinID := fmt.Sprintf("%s__%s__%s", opts.LeftID, opts.RightID, opts.Mode)
	approval, _ := loadApproval(opts.Root, joinID)
	dec := guard.Evaluate(est, len(res.Rows), lp.TotalRows, approval, time.Now())

	diff := report.BuildDiff(joinID, opts.Mode, lp, rp, res, est, dec)
	fanoutKeys := make(map[string]bool)
	for k, n := range rp.Multiplicity {
		if n > 1 {
			fanoutKeys[k] = true
		}
	}
	samples := report.BuildSamples(res, leftRaw, rightRaw, fanoutKeys, 2)

	out := &Outcome{
		JoinID: joinID, Estimate: est, Diff: diff,
		Samples: samples, Decision: dec,
	}
	if err := out.persist(opts.Root, res); err != nil {
		return nil, err
	}
	return out, nil
}

func (o *Outcome) persist(root string, res join.Result) error {
	// HELD runs never reach the released dataset; artifacts stay quarantined.
	stage := "released"
	if o.Decision.Outcome == guard.DecisionHeld {
		stage = "quarantined"
	}
	o.OutDir = filepath.Join(root, "out", stage, o.JoinID)
	if err := os.MkdirAll(o.OutDir, 0o755); err != nil {
		return err
	}

	if err := writeJSON(filepath.Join(o.OutDir, "diff_report.json"), o.Diff); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(o.OutDir, "samples.json"), o.Samples); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(o.OutDir, "joined_rows.json"), res.Rows); err != nil {
		return err
	}
	return writeJSON(filepath.Join(o.OutDir, "quarantined_rows.json"), res.Quarantined)
}

func loadGrants(root, role string) (map[string]model.SourceGrant, error) {
	perms, err := store.Open[model.RolePermission](filepath.Join(root, "config", "permissions.json"))
	if err != nil {
		return nil, err
	}
	rp, err := perms.Get(role)
	if err != nil {
		return nil, fmt.Errorf("role %q has no permission entry: %w", role, err)
	}
	return rp.Sources, nil
}

func applyGrants(records []model.Record, grants map[string]model.SourceGrant) []model.Record {
	out := make([]model.Record, len(records))
	for i, rec := range records {
		out[i] = ingest.ApplyPermission(rec, grants[rec.SourceID])
	}
	return out
}

func loadApproval(root, joinID string) (*model.Approval, error) {
	approvals, err := store.Open[model.Approval](filepath.Join(root, "config", "approvals.json"))
	if err != nil {
		return nil, err
	}
	a, err := approvals.Get(joinID)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func keysOf(records []model.Record) []string {
	keys := make([]string, len(records))
	for i, r := range records {
		keys[i] = r.Key
	}
	return keys
}

func writeJSON(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
