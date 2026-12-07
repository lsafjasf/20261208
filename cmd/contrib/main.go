package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"contribution/internal/domain"
	"contribution/internal/store"
)

const defaultWorkspacePath = "data/project.json"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	root := flag.NewFlagSet("contrib", flag.ContinueOnError)
	root.SetOutput(os.Stderr)
	path := root.String("file", defaultWorkspacePath, "workspace JSON path")
	root.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: contrib [-file PATH] <command> [flags]")
		fmt.Fprintln(os.Stderr, "commands: init, member-add, task-add, activity-add, output-add,")
		fmt.Fprintln(os.Stderr, "          mock-activity, appeal-create, appeal-material, adjudicate,")
		fmt.Fprintln(os.Stderr, "          member-leave, recalc, report, graph, show")
	}
	if err := root.Parse(args); err != nil {
		return err
	}
	remaining := root.Args()
	if len(remaining) == 0 {
		root.Usage()
		return errors.New("a command is required")
	}
	command, commandArgs := remaining[0], remaining[1:]

	switch command {
	case "init":
		return commandInit(*path, commandArgs)
	case "member-add":
		return commandMemberAdd(*path, commandArgs)
	case "task-add":
		return commandTaskAdd(*path, commandArgs)
	case "activity-add":
		return commandActivityAdd(*path, commandArgs)
	case "output-add":
		return commandOutputAdd(*path, commandArgs)
	case "mock-activity":
		return commandMockActivity(*path, commandArgs)
	case "appeal-create":
		return commandAppealCreate(*path, commandArgs)
	case "appeal-material":
		return commandAppealMaterial(*path, commandArgs)
	case "adjudicate":
		return commandAdjudicate(*path, commandArgs)
	case "member-leave":
		return commandMemberLeave(*path, commandArgs)
	case "recalc":
		return commandRecalc(*path, commandArgs)
	case "report":
		return commandReport(*path, commandArgs)
	case "graph":
		return commandGraph(*path, commandArgs)
	case "show":
		return commandShow(*path, commandArgs)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func loadWorkspace(path string) (*domain.Workspace, error) {
	workspace, err := store.Load(path)
	if err != nil {
		return nil, err
	}
	return workspace, nil
}

func saveWorkspace(path string, workspace *domain.Workspace) error {
	if err := store.Save(path, workspace); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "saved", path)
	return nil
}

func printJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func newFlagSet(name string) *flag.FlagSet {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(os.Stderr)
	return set
}

func readJSONInput(path string, target any) error {
	var reader io.Reader
	if path == "-" {
		reader = os.Stdin
	} else {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		reader = file
	}
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func required(value, name string) error {
	if value == "" {
		return fmt.Errorf("%s is required", name)
	}
	return nil
}
