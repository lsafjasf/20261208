package main

import (
	"fmt"
	"os"

	"summaryrank/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "summaryrank:", err)
		os.Exit(1)
	}
}
