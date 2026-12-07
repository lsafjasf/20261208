package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"archiveentity/internal/archive"
	"archiveentity/internal/store"
)

type Global struct {
	Data  string
	Actor string
}

func Run(args []string, stdout, stderr io.Writer) int {
	g, rest, err := parseGlobal(args)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	if len(rest) == 0 || rest[0] == "help" || rest[0] == "-h" || rest[0] == "--help" {
		printUsage(stdout)
		return 0
	}
	svc := archive.New(store.New(g.Data))
	if g.Actor != "" {
		svc.Actor = g.Actor
	}
	cmd, cmdArgs := rest[0], rest[1:]
	var run func(*archive.Service, []string, io.Writer) error
	switch cmd {
	case "init":
		run = cmdInit
	case "import":
		run = cmdImport
	case "replay":
		run = cmdReplay
	case "records":
		run = cmdRecords
	case "entities":
		run = cmdEntities
	case "candidates":
		run = cmdCandidates
	case "show":
		run = cmdShow
	case "merge":
		run = cmdMerge
	case "split":
		run = cmdSplit
	case "history":
		run = cmdHistory
	case "access":
		run = cmdAccess
	case "verify":
		run = cmdVerify
	case "export":
		run = cmdExport
	default:
		fmt.Fprintf(stderr, "error: unknown command %q\n\n", cmd)
		printUsage(stderr)
		return 1
	}
	if err := run(svc, cmdArgs, stdout); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func parseGlobal(args []string) (Global, []string, error) {
	g := Global{Data: os.Getenv("ARCHIVE_DATA")}
	if g.Data == "" {
		g.Data = "artifacts/archive.json"
	}
	for len(args) > 0 {
		a := args[0]
		if !strings.HasPrefix(a, "-") || a == "-" {
			break
		}
		if a == "--help" || a == "-h" {
			return g, args, nil
		}
		name := strings.TrimLeft(a, "-")
		inline := ""
		if i := strings.IndexByte(name, '='); i >= 0 {
			inline = name[i+1:]
			name = name[:i]
		}
		switch name {
		case "data", "actor":
			value := inline
			if value == "" {
				if len(args) < 2 {
					return g, nil, fmt.Errorf("flag --%s requires a value", name)
				}
				value = args[1]
				args = args[1:]
			}
			if name == "data" {
				g.Data = value
			} else {
				g.Actor = value
			}
			args = args[1:]
		default:
			return g, nil, fmt.Errorf("unknown global flag --%s (put it before the command)", name)
		}
	}
	return g, args, nil
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `archive - auditable historical entity resolution (Go 1.24)

Usage:
  archive [--data FILE] [--actor NAME] COMMAND [ARGS]

Commands:
  init                              create the JSON archive if absent
  import FILE                       import a JSON fixture (use - for stdin)
  replay [FILE]                     replay a batch; default is the embedded mock
  records [--kind K] [--name N]     list immutable source observations
  entities [--status S] [--kind K]  list entity nodes (default: active)
  candidates [--kind K] [--name N]  show hint-only entity candidates
  show ENTITY [--json]              expand every original name, source and interval
  merge E1 E2 [...]                 manual merge with --basis/--cite evidence
  split ENTITY --restore            undo the immediate merge and restore parents
  split ENTITY --extract R1,R2      move exact records into a new entity
  history [--entity E] [--json]     show the hash-chained revision log
  access [--json]                   show hash-chained access provenance
  verify                            recompute both hash chains
  export FILE                       write a full JSON snapshot

Safety model:
  - Import never merges records; every record starts as an independent entity.
  - "candidates" are hints only and are never written as facts.
  - merge/split require --basis and resolvable --cite record:/source: references.
  - split --restore reactivates the immediate merge parents with exact record sets.

Example:
  archive --data artifacts/archive.json replay
  archive --data artifacts/archive.json candidates --kind person --name 李伟
  archive --data artifacts/archive.json merge ent-r-liwei-1912-teacher \
    ent-r-liwei-1914-roster --label "李伟（待考）" --basis "same source/context/time" \
    --cite record:r-liwei-1912-teacher --cite record:r-liwei-1914-roster
`)
}

func writeJSON(w io.Writer, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", raw)
	return err
}
