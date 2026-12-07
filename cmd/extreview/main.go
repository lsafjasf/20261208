package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "ingest":
		err = runIngest(args)
	case "list":
		err = runList(args)
	case "review":
		err = runReview(args)
	case "batch-fix":
		err = runBatchFix(args)
	case "report":
		err = runReport(args)
	case "mock":
		err = runMock(args)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `extreview - extreme-value review workflow

usage:
  extreview mock --out FILE              write local mock boundary dataset
  extreview ingest --state DIR --in FILE run one review round, persist state
  extreview list --state DIR             list pending candidates
  extreview review --state DIR --id ID --decision keep|fix|defer --reason TEXT
  extreview batch-fix --state DIR        repair unconfirmed candidates only
  extreview report --state DIR           show last-round comparison and stats
`)
}
