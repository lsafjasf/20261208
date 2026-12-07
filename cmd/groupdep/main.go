package main

import (
	"os"

	"groupdep"
)

func main() {
	cli := groupdep.NewCLI(os.Stdout, os.Stderr)
	os.Exit(cli.Run(os.Args[1:]))
}
