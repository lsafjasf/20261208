// Command batchimport runs the fault-tolerant batch import and repair flow.
//
// Typical demo:
//
//	batchimport mock
//	batchimport import
//	batchimport import   # repeated submission replays the idempotent result
//	batchimport repair
//	batchimport retry
//	batchimport verify
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/lsafjasf/20261208/internal/cli"
)

func main() {
	if err := cli.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "batchimport: %v\n", err)
		os.Exit(1)
	}
}
