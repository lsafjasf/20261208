// Command joinaudit audits cross-source joins for row-count fidelity:
// key profiling, cardinality estimation, before/after diff, traceable
// samples and interval-based downstream gating with manual approvals.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"joinaudit/internal/guard"
	"joinaudit/internal/ingest"
	"joinaudit/internal/mockgen"
	"joinaudit/internal/model"
	"joinaudit/internal/pipeline"
	"joinaudit/internal/profile"
	"joinaudit/internal/report"
	"joinaudit/internal/store"
)

const usage = `joinaudit - cross-source join row-count auditor (Go 1.24 stdlib only)

usage:
  joinaudit init --root DIR
  joinaudit profile --root DIR --source ID
  joinaudit run --root DIR --left ID --right ID --role ROLE [--mode left|inner]
                 [--cap 1.5] [--tolerance 0.10]
  joinaudit verify --root DIR --join ID [--stage released|quarantined]
  joinaudit approve --root DIR --join ID --multiplier 1.8 --reason TEXT --reviewer NAME
                    [--expires-at RFC3339]
  joinaudit approvals --root DIR

exit codes: 0 ok/proceed, 2 usage error, 3 downstream held by guard
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "init":
		err = cmdInit(os.Args[2:])
	case "profile":
		err = cmdProfile(os.Args[2:])
	case "run":
		err = cmdRun(os.Args[2:])
	case "verify":
		err = cmdVerify(os.Args[2:])
	case "approve":
		err = cmdApprove(os.Args[2:])
	case "approvals":
		err = cmdListApprovals(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
}

func flags(args []string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) < 3 || a[:2] != "--" {
			continue
		}
		name := a[2:]
		if i+1 < len(args) && (len(args[i+1]) < 2 || args[i+1][:2] != "--") {
			out[name] = args[i+1]
			i++
		} else {
			out[name] = "true"
		}
	}
	return out
}

func cmdInit(args []string) error {
	f := flags(args)
	root := f["root"]
	if root == "" {
		return fmt.Errorf("--root is required")
	}
	summary, err := mockgen.Generate(root)
	if err != nil {
		return err
	}
	fmt.Println("mock generated under", root)
	fmt.Println("injected:", summary)
	return nil
}

func cmdProfile(args []string) error {
	f := flags(args)
	root, sid := f["root"], f["source"]
	if root == "" || sid == "" {
		return fmt.Errorf("--root and --source are required")
	}
	sources, err := store.Open[model.Source](filepath.Join(root, "config", "sources.json"))
	if err != nil {
		return err
	}
	src, err := sources.Get(sid)
	if err != nil {
		return err
	}
	records, err := ingest.Load(root, src)
	if err != nil {
		return err
	}
	keys := make([]string, len(records))
	for i, r := range records {
		keys[i] = r.Key
	}
	printJSON(profile.Build(sid, keys))
	return nil
}

func cmdRun(args []string) error {
	f := flags(args)
	if f["root"] == "" || f["left"] == "" || f["right"] == "" || f["role"] == "" {
		return fmt.Errorf("--root, --left, --right and --role are required")
	}
	opts := pipeline.Options{
		Root: f["root"], LeftID: f["left"], RightID: f["right"],
		Role: f["role"], Mode: f["mode"],
	}
	if v := f["cap"]; v != "" {
		c, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return fmt.Errorf("invalid --cap: %w", err)
		}
		opts.MultiplierCap = c
	}
	if v := f["tolerance"]; v != "" {
		t, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return fmt.Errorf("invalid --tolerance: %w", err)
		}
		opts.Tolerance = t
	}

	out, err := pipeline.Run(opts)
	if err != nil {
		return err
	}

	fmt.Println("join id:    ", out.JoinID)
	fmt.Println("estimate:   ", out.Estimate.PointEstimate,
		"rows; guard interval",
		fmt.Sprintf("[%d,%d]", out.Estimate.Interval.Lower, out.Estimate.Interval.Upper))
	fmt.Println("actual:     ", out.Diff.AfterRows,
		"rows; multiplier vs left =", out.Diff.RowMultiplier)
	fmt.Println("decision:   ", out.Decision.Outcome, "-", out.Decision.Reason)
	fmt.Println("artifacts:  ", out.OutDir)

	if out.Decision.Outcome == guard.DecisionHeld {
		os.Exit(3)
	}
	return nil
}

func cmdVerify(args []string) error {
	f := flags(args)
	root, joinID := f["root"], f["join"]
	if root == "" || joinID == "" {
		return fmt.Errorf("--root and --join are required")
	}
	stage := f["stage"]
	if stage == "" {
		stage = "released"
	}
	path := filepath.Join(root, "out", stage, joinID, "samples.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var samples []report.Sample
	if err := json.Unmarshal(raw, &samples); err != nil {
		return err
	}
	allOK := true
	for _, s := range samples {
		mark := "OK "
		if !s.TraceOK {
			mark = "BAD"
			allOK = false
		}
		fmt.Printf("[%s] %-28s %s\n", mark, s.Case, s.TraceNote)
	}
	if !allOK {
		return fmt.Errorf("traceability verification failed")
	}
	fmt.Println("all samples trace back to original source records and keys")
	return nil
}

func cmdListApprovals(args []string) error {
	f := flags(args)
	root := f["root"]
	if root == "" {
		return fmt.Errorf("--root is required")
	}
	approvals, err := store.Open[model.Approval](joinPath(root, "config", "approvals.json"))
	if err != nil {
		return err
	}
	for _, k := range approvals.Keys() {
		a, _ := approvals.Get(k)
		fmt.Printf("%s  multiplier=%.2f  reviewer=%s  at=%s\n  reason: %s\n",
			a.JoinID, a.AcceptedMultiplier, a.Reviewer, a.ApprovedAt, a.Rationale)
	}
	return nil
}

func cmdApprove(args []string) error {
	f := flags(args)
	if f["root"] == "" || f["join"] == "" || f["multiplier"] == "" ||
		f["reason"] == "" || f["reviewer"] == "" {
		return fmt.Errorf("--root, --join, --multiplier, --reason and --reviewer are required")
	}
	mult, err := strconv.ParseFloat(f["multiplier"], 64)
	if err != nil {
		return fmt.Errorf("invalid --multiplier: %w", err)
	}
	if mult <= 0 {
		return fmt.Errorf("--multiplier must be positive")
	}

	path := joinPath(f["root"], "config", "approvals.json")
	approvals, err := store.Open[model.Approval](path)
	if err != nil {
		return err
	}
	approval := model.Approval{
		JoinID:             f["join"],
		AcceptedMultiplier: mult,
		Rationale:          f["reason"],
		Reviewer:           f["reviewer"],
		ApprovedAt:         time.Now().UTC().Format(time.RFC3339),
		ExpiresAt:          f["expires-at"],
	}
	approvals.Put(approval.JoinID, approval)
	if err := approvals.Save(); err != nil {
		return err
	}
	fmt.Printf("approval recorded for %s (multiplier %.2f, reviewer %s)\n",
		approval.JoinID, mult, approval.Reviewer)
	return nil
}

func joinPath(root string, parts ...string) string {
	return filepath.Join(append([]string{root}, parts...)...)
}

func printJSON(v any) {
	raw, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(raw))
}
