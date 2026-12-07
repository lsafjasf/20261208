// Command faultrca runs the manufacturing fault root-cause analysis flow
// from the command line. All state lives in JSON files under --state.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"faultrca/internal/domain"
	"faultrca/internal/engine"
	"faultrca/internal/replay"
	"faultrca/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "faultrca:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return fmt.Errorf("subcommand required")
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "demo":
		return runDemo(rest)
	case "ingest":
		return cmdIngest(rest)
	case "run":
		return cmdRun(rest)
	case "exclude":
		return cmdExclude(rest, false)
	case "reinclude":
		return cmdExclude(rest, true)
	case "repair":
		return cmdRepair(rest)
	case "status":
		return cmdStatus(rest)
	case "version":
		fmt.Println("faultrca (go1.24 stdlib)")
		return nil
	default:
		usage()
		return fmt.Errorf("unknown subcommand %q", cmd)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `faultrca - manufacturing fault root-cause analysis

subcommands:
  demo     --state DIR                 scripted end-to-end scenario
  ingest   --state DIR --logs FILE     append JSON log records
  run      --state DIR [--logs FILE]   run one analysis round
  exclude  --state DIR --device .. --batch .. --shift .. --fault .. --reason .. [--operator ..]
  reinclude --state DIR --device .. --batch .. --shift .. --fault .. [--note ..]
  repair   --state DIR --id .. --device .. --batch .. --shift .. --fault .. --action ..
  status   --state DIR                 print the latest analysis snapshot
`)
}

func commonFlags(fs *flag.FlagSet) *string {
	return fs.String("state", "state", "directory holding JSON state files")
}

func openEngine(stateDir string) (*engine.Engine, *store.Store, error) {
	st, err := store.New(stateDir)
	if err != nil {
		return nil, nil, err
	}
	eng := engine.New(st, replay.NewMock(), engine.Config{
		WindowSize:     time.Hour,
		LowSampleMin:   3,
		AnomalyMinHits: 5,
	})
	return eng, st, nil
}

func loadLogs(path string) ([]domain.LogRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read logs: %w", err)
	}
	var records []domain.LogRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("decode logs: %w", err)
	}
	return records, nil
}

func keyFlags(fs *flag.FlagSet) (device, batch, shift, fault *string) {
	device = fs.String("device", "", "device id")
	batch = fs.String("batch", "", "batch id")
	shift = fs.String("shift", "", "shift id")
	fault = fs.String("fault", "", "fault code")
	return device, batch, shift, fault
}

func cmdIngest(rest []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	stateDir := commonFlags(fs)
	logsPath := fs.String("logs", "", "JSON file of log records")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	records, err := loadLogs(*logsPath)
	if err != nil {
		return err
	}
	eng, st, err := openEngine(*stateDir)
	if err != nil {
		return err
	}
	defer st.Close()
	rep, err := eng.RunRound(records)
	if err != nil {
		return err
	}
	printReport(rep)
	return nil
}

func cmdRun(rest []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	stateDir := commonFlags(fs)
	logsPath := fs.String("logs", "", "optional JSON file of new log records")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	var records []domain.LogRecord
	if *logsPath != "" {
		loaded, err := loadLogs(*logsPath)
		if err != nil {
			return err
		}
		records = loaded
	}
	eng, st, err := openEngine(*stateDir)
	if err != nil {
		return err
	}
	defer st.Close()
	rep, err := eng.RunRound(records)
	if err != nil {
		return err
	}
	printReport(rep)
	return nil
}

func cmdExclude(rest []string, reinclude bool) error {
	fs := flag.NewFlagSet("exclude", flag.ContinueOnError)
	stateDir := commonFlags(fs)
	device, batch, shift, fault := keyFlags(fs)
	reason := fs.String("reason", "", "manual exclusion reason")
	operator := fs.String("operator", "analyst", "operator name")
	note := fs.String("note", "manual re-inclusion", "re-inclusion note")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	key := domain.CandidateKey{
		DeviceID: *device, BatchID: *batch, Shift: *shift, FaultCode: *fault,
	}
	eng, st, err := openEngine(*stateDir)
	if err != nil {
		return err
	}
	defer st.Close()
	if reinclude {
		return eng.Reinclude(key, *operator, *note)
	}
	exc, err := eng.Exclude(key, *reason, *operator)
	if err != nil {
		return err
	}
	fmt.Printf("exclusion %s recorded: %s\n", exc.ID, exc.Reason)
	return nil
}

func cmdRepair(rest []string) error {
	fs := flag.NewFlagSet("repair", flag.ContinueOnError)
	stateDir := commonFlags(fs)
	device, batch, shift, fault := keyFlags(fs)
	id := fs.String("id", "", "repair record id")
	action := fs.String("action", "", "maintenance action taken")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	eng, st, err := openEngine(*stateDir)
	if err != nil {
		return err
	}
	defer st.Close()
	return eng.AddRepair(domain.RepairRecord{
		ID: *id, DeviceID: *device, BatchID: *batch, Shift: *shift,
		FaultCode: *fault, Action: *action,
	})
}

func cmdStatus(rest []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	stateDir := commonFlags(fs)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	eng, st, err := openEngine(*stateDir)
	if err != nil {
		return err
	}
	defer st.Close()
	snap, err := eng.Snapshot()
	if err != nil {
		return err
	}
	printSnapshot(snap)
	return nil
}
