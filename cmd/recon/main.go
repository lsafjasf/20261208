package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"recon"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "replay":
		err = cmdReplay()
	case "diff":
		err = cmdDiff()
	case "ingest":
		err = cmdIngest()
	case "reconcile":
		err = cmdReconcile()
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
  recon replay   -dir data                       replay local mock samples into the store
  recon diff     -dir data -a ID:VER -b ID:VER   show the diff view (falls back to raw query)
  recon ingest   -dir data -file report.json     store a report; late data becomes supplemental
  recon reconcile -dir data -a ID:VER -b ID:VER -conclusion TEXT
                                                 record write-off basis and conclusion side by side`)
}

func flagValue(args []string, name, def string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return def
}

func cmdReplay() error {
	dir := flagValue(os.Args[2:], "-dir", "data")
	s, err := recon.OpenStore(dir)
	if err != nil {
		return err
	}
	generated := time.Date(2026, 3, 9, 1, 0, 0, 0, time.UTC)
	mock := recon.SampleMock()
	reports := mock.Replay("daily-sales", "sales", "gross", "2026-03-08", "snap-20260309-01", generated,
		"Asia/Shanghai", "UTC")
	for _, r := range reports {
		res, err := recon.Ingest(s, r)
		if err != nil {
			return err
		}
		fmt.Println(res.Note, r.Timezone, "value", r.Value)
	}
	return s.Save()
}

func parseRef(ref string) (string, int, error) {
	var ver int
	for i := len(ref) - 1; i >= 0; i-- {
		if ref[i] == ':' {
			if _, err := fmt.Sscanf(ref[i+1:], "%d", &ver); err != nil {
				return "", 0, fmt.Errorf("bad version in %q", ref)
			}
			return ref[:i], ver, nil
		}
	}
	return "", 0, fmt.Errorf("ref %q must look like ID:VERSION", ref)
}

func loadPair(dir string) (recon.Report, recon.Report, *recon.Store, error) {
	s, err := recon.OpenStore(dir)
	if err != nil {
		return recon.Report{}, recon.Report{}, nil, err
	}
	idA, verA, err := parseRef(flagValue(os.Args[2:], "-a", ""))
	if err != nil {
		return recon.Report{}, recon.Report{}, nil, err
	}
	idB, verB, err := parseRef(flagValue(os.Args[2:], "-b", ""))
	if err != nil {
		return recon.Report{}, recon.Report{}, nil, err
	}
	a, ok := s.Find(idA, verA)
	if !ok {
		return recon.Report{}, recon.Report{}, nil, fmt.Errorf("report %s v%d not found", idA, verA)
	}
	b, ok := s.Find(idB, verB)
	if !ok {
		return recon.Report{}, recon.Report{}, nil, fmt.Errorf("report %s v%d not found", idB, verB)
	}
	return a, b, s, nil
}

func cmdDiff() error {
	dir := flagValue(os.Args[2:], "-dir", "data")
	a, b, _, err := loadPair(dir)
	if err != nil {
		return err
	}
	view, err := recon.Diff(a, b)
	if err != nil {
		return err
	}
	out, _ := json.MarshalIndent(view, "", "  ")
	fmt.Println(string(out))
	return nil
}

func cmdIngest() error {
	dir := flagValue(os.Args[2:], "-dir", "data")
	file := flagValue(os.Args[2:], "-file", "")
	if file == "" {
		return fmt.Errorf("-file is required")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var r recon.Report
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	s, err := recon.OpenStore(dir)
	if err != nil {
		return err
	}
	res, err := recon.Ingest(s, r)
	if err != nil {
		return err
	}
	fmt.Println(res.Note)
	return s.Save()
}

func cmdReconcile() error {
	dir := flagValue(os.Args[2:], "-dir", "data")
	conclusion := flagValue(os.Args[2:], "-conclusion", "")
	if conclusion == "" {
		return fmt.Errorf("-conclusion is required")
	}
	a, b, s, err := loadPair(dir)
	if err != nil {
		return err
	}
	view, err := recon.Diff(a, b)
	if err != nil {
		return err
	}
	s.Record(recon.Reconciliation{
		ID:         fmt.Sprintf("rec-%d", len(s.Reconciliations)+1),
		Metric:     a.Metric,
		CreatedAt:  time.Now().UTC(),
		Basis:      view,
		Conclusion: conclusion,
	})
	if err := s.Save(); err != nil {
		return err
	}
	fmt.Println("recorded reconciliation with basis and conclusion side by side")
	return nil
}
