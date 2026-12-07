package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"peerreview/internal/domain"
	"peerreview/internal/mock"
	"peerreview/internal/peer"
	"peerreview/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	args = reorderDir(args)
	root := flag.NewFlagSet("peerreview", flag.ContinueOnError)
	dir := root.String("dir", "data", "JSON data directory")
	if err := root.Parse(args); err != nil {
		return err
	}
	rest := root.Args()
	if len(rest) == 0 {
		fmt.Print(usage)
		return nil
	}
	dataStore := store.New(*dir)
	command := rest[0]
	commandArgs := rest[1:]
	if command == "demo" {
		return runDemo(dataStore)
	}
	svc := peer.New(dataStore, time.Now)
	if command == "init" {
		return cmdInit(svc)
	}
	if err := svc.Load(); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("no state in %s; run init first", dataStore.Dir())
		}
		return err
	}
	switch command {
	case "assign":
		return cmdAssign(svc, commandArgs)
	case "review":
		return cmdReview(svc, commandArgs)
	case "reply":
		return cmdReply(svc, commandArgs)
	case "flag":
		return cmdFlag(svc, commandArgs)
	case "revise":
		return cmdRevise(svc, commandArgs)
	case "transfer":
		return cmdTransfer(svc, commandArgs)
	case "report":
		return cmdReport(svc, dataStore.Dir(), commandArgs)
	case "scores":
		return cmdScores(svc, commandArgs)
	case "show":
		data, err := json.MarshalIndent(svc.State(), "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	default:
		return fmt.Errorf("unknown command %q\n\n%s", command, usage)
	}
}

func reorderDir(args []string) []string {
	dir := ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-dir" || arg == "--dir":
			if i+1 < len(args) {
				dir = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "-dir="):
			dir = strings.TrimPrefix(arg, "-dir=")
		case strings.HasPrefix(arg, "--dir="):
			dir = strings.TrimPrefix(arg, "--dir=")
		default:
			rest = append(rest, arg)
		}
	}
	if dir != "" {
		return append([]string{"-dir", dir}, rest...)
	}
	return rest
}

const usage = `peer review workflow (Go 1.24 standard library)

usage:
  peerreview -dir <data-dir> <command> [flags]

commands:
  init        seed the local mock work revision
  demo        run the complete revision/dedup/transfer/expiry scenario
  assign      assign all current paragraphs to a reviewer
  review      submit or update a score and comment on one anchored paragraph
  reply       append a reply to a review (works for expired history)
  flag        append a review flag
  revise      append a work revision (-mock v2 or -paragraphs file.json)
  transfer    transfer an assignment; -confirm-version is mandatory
  report      write the anonymized JSON report
  scores      print the current per-assignment and work score
  show        print the authoritative state JSON
`

func cmdInit(svc *peer.Service) error {
	work := mock.InitialWork(time.Now().UTC())
	if err := svc.Init(work); err != nil {
		return err
	}
	fmt.Printf("initialized %s at v%d in %s\n", work.ID, work.CurrentVersion, svc.Store().Dir())
	return nil
}

func cmdAssign(svc *peer.Service, args []string) error {
	fs := flag.NewFlagSet("assign", flag.ContinueOnError)
	work := fs.String("work", mock.WorkID, "work id")
	reviewer := fs.String("reviewer", "", "reviewer id")
	round := fs.Int("round", 1, "review round")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *reviewer == "" {
		return fmt.Errorf("assign: -reviewer is required")
	}
	assignment, merged, err := svc.Assign(*work, *reviewer, *round)
	if err != nil {
		return err
	}
	fmt.Printf("assignment=%s alias=%s merged=%v anchors=%d version=v%d\n",
		assignment.ID, assignment.AnonymousAs, merged, len(assignment.Anchors), assignment.CurrentVersion)
	return nil
}

func cmdReview(svc *peer.Service, args []string) error {
	fs := flag.NewFlagSet("review", flag.ContinueOnError)
	assignment := fs.String("assignment", "", "assignment id")
	anchorID := fs.String("anchor", "", "paragraph anchor id")
	body := fs.String("body", "", "review body")
	score := fs.Int("score", 0, "score 1..5")
	if err := fs.Parse(args); err != nil {
		return err
	}
	review, err := svc.SubmitReview(peer.ReviewRequest{
		AssignmentID: *assignment, AnchorID: *anchorID, Body: *body, Score: *score,
	})
	if err != nil {
		return err
	}
	fmt.Printf("review=%s alias=%s anchor=%s score=%d status=%s\n",
		review.ID, review.AnonymousAs, review.Anchor.AnchorID, review.Score, review.Status)
	return nil
}

func cmdReply(svc *peer.Service, args []string) error {
	fs := flag.NewFlagSet("reply", flag.ContinueOnError)
	review := fs.String("review", "", "review id")
	reviewer := fs.String("reviewer", "", "reviewer id")
	parent := fs.String("parent", "", "optional parent reply id")
	body := fs.String("body", "", "reply body")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reply, err := svc.AddReply(*review, *reviewer, *parent, *body)
	if err != nil {
		return err
	}
	fmt.Printf("reply=%s review=%s alias=%s\n", reply.ID, reply.ReviewID, reply.AnonymousAs)
	return nil
}

func cmdFlag(svc *peer.Service, args []string) error {
	fs := flag.NewFlagSet("flag", flag.ContinueOnError)
	review := fs.String("review", "", "review id")
	reviewer := fs.String("reviewer", "", "reviewer id")
	kind := fs.String("kind", "", "flag kind")
	note := fs.String("note", "", "flag note")
	if err := fs.Parse(args); err != nil {
		return err
	}
	flag, err := svc.AddFlag(peer.FlagRequest{
		ReviewID: *review, ReviewerID: *reviewer, Kind: *kind, Note: *note,
	})
	if err != nil {
		return err
	}
	fmt.Printf("flag=%s review=%s kind=%s\n", flag.ID, flag.ReviewID, flag.Kind)
	return nil
}

func cmdRevise(svc *peer.Service, args []string) error {
	fs := flag.NewFlagSet("revise", flag.ContinueOnError)
	work := fs.String("work", mock.WorkID, "work id")
	mockRevision := fs.String("mock", "", "use a built-in revision: v2")
	input := fs.String("paragraphs", "", "JSON file containing [{anchorId,text}]")
	note := fs.String("note", "new revision", "revision note")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var paragraphs []domain.Paragraph
	switch {
	case *mockRevision == "v2":
		paragraphs = mock.RevisionV2(time.Now().UTC()).Paragraphs
	case *input != "":
		data, err := os.ReadFile(*input)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &paragraphs); err != nil {
			return err
		}
	default:
		return fmt.Errorf("revise: provide -mock v2 or -paragraphs file.json")
	}
	revision, decisions, err := svc.Revise(*work, *note, paragraphs)
	if err != nil {
		return err
	}
	expired := 0
	for _, d := range decisions {
		if d.Decision == "expired" {
			expired++
		}
	}
	fmt.Printf("revision=v%d anchors=%d rechecked=%d expired=%d\n",
		revision.Version, len(revision.Paragraphs), len(decisions), expired)
	return nil
}

func cmdTransfer(svc *peer.Service, args []string) error {
	fs := flag.NewFlagSet("transfer", flag.ContinueOnError)
	assignment := fs.String("assignment", "", "source assignment id")
	to := fs.String("to", "", "target reviewer id")
	confirm := fs.Int("confirm-version", 0, "confirmed current work version")
	anchors := fs.String("anchors", "", "optional comma-separated anchor ids")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var ids []string
	if *anchors != "" {
		for _, id := range strings.Split(*anchors, ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
	}
	transfer, target, err := svc.Transfer(*assignment, *to, *confirm, ids)
	if err != nil {
		return err
	}
	fmt.Printf("transfer=%s confirmed=v%d target=%s alias=%s anchors=%d dropped=%d reanchored=%d\n",
		transfer.ID, transfer.ConfirmedVersion, target.ID, target.AnonymousAs,
		len(transfer.Anchors), len(transfer.DroppedAnchorIDs), len(transfer.ReanchoredAnchorIDs))
	return nil
}

func cmdReport(svc *peer.Service, dir string, args []string) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	work := fs.String("work", mock.WorkID, "work id")
	out := fs.String("out", dir+"/report.json", "report path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	report, err := svc.Report(*work)
	if err != nil {
		return err
	}
	if err := peer.WriteJSON(*out, report); err != nil {
		return err
	}
	fmt.Printf("work=%s v%d score=%.2f countedAssignments=%d expiredRetained=%d\n",
		report.WorkID, report.CurrentVersion, report.Score.WorkScore,
		report.Score.CountedAssignments, report.ExpiredRetained)
	fmt.Println("report written to", *out)
	return nil
}

func cmdScores(svc *peer.Service, args []string) error {
	fs := flag.NewFlagSet("scores", flag.ContinueOnError)
	work := fs.String("work", mock.WorkID, "work id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	printScores(svc.Scores(*work))
	return nil
}
