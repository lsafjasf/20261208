// Command handoff checks a cross-team hand-off against per-item receipts,
// document ACL/version/lifecycle metadata, replacement plans and a local mock
// attachment inventory.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"handoffcheck/internal/handoff"
	"handoffcheck/internal/mockattachments"
)

const (
	exitCanProceed = 0
	exitBlocked    = 1
	exitUsage      = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("handoff", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		scopePath       = fs.String("scope", "", "hand-off scope JSON (required)")
		receiptsPath    = fs.String("receipts", "", "per-item receipt JSON (required)")
		replacements    = fs.String("replacements", "", "replacement relationship JSON (required)")
		attachmentsPath = fs.String("attachments", "", "local mock attachment inventory JSON (required)")
		nowValue        = fs.String("now", "", "evaluation date: YYYY-MM-DD or RFC3339 (default: today)")
		window          = fs.Int("escalation-window", handoff.DefaultEscalationWindowDays,
			"days before sunset at which pending replacement becomes blocking")
		outPath = fs.String("out", "", "write the JSON report to this file instead of stdout")
		quiet   = fs.Bool("quiet", false, "suppress the human-readable summary on stderr")
	)
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected positional arguments: %v\n", fs.Args())
		return exitUsage
	}
	required := []struct {
		name  string
		value *string
	}{
		{"scope", scopePath},
		{"receipts", receiptsPath},
		{"replacements", replacements},
		{"attachments", attachmentsPath},
	}
	for _, req := range required {
		if *req.value == "" {
			fmt.Fprintf(stderr, "-%s is required\n", req.name)
			fs.Usage()
			return exitUsage
		}
	}
	if *window < 0 {
		fmt.Fprintln(stderr, "-escalation-window must be >= 0")
		return exitUsage
	}

	opts := handoff.Options{EscalationWindowDays: *window}
	if *nowValue != "" {
		parsed, err := parseNow(*nowValue)
		if err != nil {
			fmt.Fprintf(stderr, "invalid -now value: %v\n", err)
			return exitUsage
		}
		opts.Now = parsed
	}

	inputs, err := handoff.LoadInputs(*scopePath, *receiptsPath, *replacements, *attachmentsPath)
	if err != nil {
		fmt.Fprintf(stderr, "load inputs: %v\n", err)
		return exitUsage
	}

	report := handoff.Evaluate(inputs, mockattachments.New(inputs.Attachments), opts)
	if *outPath != "" {
		if err := writeReport(*outPath, report); err != nil {
			fmt.Fprintf(stderr, "write report: %v\n", err)
			return exitUsage
		}
	} else if err := report.WriteJSON(stdout); err != nil {
		fmt.Fprintf(stderr, "write report: %v\n", err)
		return exitUsage
	}

	if !*quiet {
		fmt.Fprintf(stderr, "handoff %s: %s (can_proceed=%t, complete=%t)\n",
			report.HandoffID, report.OverallStatus, report.CanProceed, report.Complete)
	}
	if !report.CanProceed {
		return exitBlocked
	}
	return exitCanProceed
}

func parseNow(value string) (time.Time, error) {
	if parsed, err := time.ParseInLocation("2006-01-02", value, time.UTC); err == nil {
		return parsed, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("want YYYY-MM-DD or RFC3339, got %q", value)
	}
	return parsed, nil
}

func writeReport(path string, report handoff.Report) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return report.WriteJSON(f)
}
