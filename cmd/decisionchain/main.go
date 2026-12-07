package main

import (
	"os"

	"decisionchain"
)

func main() {
	os.Exit(decisionchain.Run(os.Args[1:], os.Stdout, os.Stderr))
}
