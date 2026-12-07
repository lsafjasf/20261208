package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"hwdiag/internal/hwdiag"
)

func main() {
	outDir := "artifacts"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fatal(err)
	}

	ledger := hwdiag.BuildLedger()
	report := hwdiag.BuildReport(ledger)

	if err := writeJSON(filepath.Join(outDir, "hwdiag_ledger.json"), ledger); err != nil {
		fatal(err)
	}
	if err := writeJSON(filepath.Join(outDir, "hwdiag_report.json"), report); err != nil {
		fatal(err)
	}

	fmt.Printf("wrote %s/hwdiag_ledger.json and %s/hwdiag_report.json\n", outDir, outDir)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "hwdiag:", err)
	os.Exit(1)
}
