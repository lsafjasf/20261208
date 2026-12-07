// Command handover 是课程负责人交接系统的命令行入口。
package main

import (
	"os"

	"coursehandover/handover"
)

func main() {
	os.Exit(handover.RunCLI(os.Args[1:], os.Stdout, os.Stderr))
}
