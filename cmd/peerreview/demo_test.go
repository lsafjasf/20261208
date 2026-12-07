package main

import (
	"encoding/json"
	"os"
	"testing"

	"peerreview/internal/peer"
	"peerreview/internal/store"
)

func TestDemoWritesCompleteEvidence(t *testing.T) {
	dir := t.TempDir()
	st := store.New(dir)
	if err := runDemo(st); err != nil {
		t.Fatalf("demo: %v", err)
	}
	for _, name := range []string{
		"state.json", "transfer_anchors.json", "expiry_decisions.json",
		"score_history.json", "identity_anchors.json", "report.json",
	} {
		if _, err := os.Stat(dir + "/" + name); err != nil {
			t.Fatalf("missing evidence %s: %v", name, err)
		}
	}
	data, err := os.ReadFile(dir + "/report.json")
	if err != nil {
		t.Fatal(err)
	}
	var report peer.Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if report.Score.WorkScore != 4.33 || report.Score.CountedAssignments != 3 ||
		report.ExpiredRetained != 4 {
		t.Fatalf("unexpected demo report: score=%+v expired=%d",
			report.Score, report.ExpiredRetained)
	}
}
