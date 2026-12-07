// Command reviewcards runs the mock review-card pipeline end to end and
// writes the combined JSON report to stdout (or -output path).
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"reviewcards/internal/material"
	"reviewcards/internal/pipeline"
)

func main() {
	output := flag.String("output", "", "write JSON report to this path instead of stdout")
	flag.Parse()

	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

	var err error
	if *output == "" {
		err = pipeline.Run(material.MockV1(), material.MockV2(), now, os.Stdout)
	} else {
		err = writeFile(*output, now)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pipeline failed:", err)
		os.Exit(1)
	}
}

func writeFile(path string, now time.Time) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return pipeline.Run(material.MockV1(), material.MockV2(), now, file)
}
