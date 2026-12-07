package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"defectreview/review"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "mock":
		err = cmdMock(os.Args[2:])
	case "list":
		err = cmdList(os.Args[2:])
	case "register":
		err = cmdRegister(os.Args[2:])
	case "candidate":
		err = cmdCandidate(os.Args[2:])
	case "review":
		err = cmdReview(os.Args[2:])
	case "adjudicate":
		err = cmdAdjudicate(os.Args[2:])
	case "conflicts":
		err = cmdConflicts(os.Args[2:])
	case "queue":
		err = cmdQueue(os.Args[2:])
	case "export":
		err = cmdExport(os.Args[2:])
	case "upgrade":
		err = cmdUpgrade(os.Args[2:])
	case "zoom":
		err = cmdZoom(os.Args[2:])
	case "demo":
		err = cmdDemo(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  defectreview mock       -dir data
  defectreview list       -dir data
  defectreview register   -dir data -id ID -version N -path FILE -batch BATCH [-source TEXT]
  defectreview candidate  -dir data -image ID -version N -category NAME -confidence F -box X,Y,W,H -model NAME [-source TEXT] [-batch ID]
  defectreview review     -dir data -candidate ID -label NAME -by OPERATOR [-disposition accept|rework|scrap] [-image-verdict accept|rework|scrap] [-source manual-review|boundary-mock|imported] [-box X,Y,W,H] [-zoom X,Y,W,H] [-zoom-scale N] [-note TEXT]
  defectreview adjudicate -dir data -conflict ID -label NAME -by OPERATOR [-disposition ...] [-image-verdict ...] [-note TEXT]
  defectreview conflicts  -dir data
  defectreview queue      -dir data
  defectreview export     -dir data
  defectreview upgrade    -dir data -model MODEL
  defectreview zoom       -dir data -image ID [-version N] -box X,Y,W,H -scale N [-out FILE]
  defectreview demo       -dir ./demo-data

Review coordinates are always original-image pixels. Queue priorities combine
category, confidence, batch rules and manual image verdicts. Training export
contains confirmed labels only; unresolved conflicts stay in conflicts.json.`)
}

func newFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	return flags
}

func printJSON(value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func openService(dir string) (*review.Service, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("-dir is required")
	}
	return review.NewService(dir)
}

func parseDispositionFlag(value string) (review.Disposition, error) {
	return review.ParseDisposition(value)
}
