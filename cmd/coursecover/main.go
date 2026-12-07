package main

import (
	"os"

	"coursecover"
)

func main() {
	os.Exit(coursecover.Run(os.Args[1:], os.Stdout, os.Stderr))
}
