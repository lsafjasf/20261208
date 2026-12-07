package pipeline

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"reviewcards/internal/material"
	"reviewcards/internal/report"
)

func runReport(t *testing.T) report.Report {
	t.Helper()
	var buf bytes.Buffer
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	if err := Run(material.MockV1(), material.MockV2(), now, &buf); err != nil {
		t.Fatalf("pipeline run: %v", err)
	}
	var rep report.Report
	if err := json.Unmarshal(buf.Bytes(), &rep); err != nil {
		t.Fatalf("report is not valid JSON: %v\n%s", err, buf.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(buf.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"mergeSources", "orphanDecisions", "progressSnapshots", "studyQueue"} {
		if string(raw[key]) == "null" {
			t.Fatalf("JSON field %s serialized as null", key)
		}
	}
	return rep
}

func TestPipelineEndToEnd(t *testing.T) {
	rep := runReport(t)

	if rep.MaterialVersion != "v2" {
		t.Fatalf("version = %q", rep.MaterialVersion)
	}

	// Incomplete facts never enter the queue but are reported.
	if len(rep.Rejected) != 2 {
		t.Fatalf("rejected = %+v, want 2", rep.Rejected)
	}

	// Duplicate go-scheduling cards merge and keep both material sources.
	if len(rep.MergeSources) != 1 {
		t.Fatalf("merge records = %+v", rep.MergeSources)
	}
	merge := rep.MergeSources[0]
	if merge.ConceptKey != "go-scheduling" || len(merge.Sources) != 2 {
		t.Fatalf("merge did not retain both sources: %+v", merge)
	}

	cards := map[string]struct {
		status   string
		sources  int
		answers  int
		altStems int
	}{}
	for _, card := range rep.StudyQueue {
		answers := 0
		for _, progress := range card.Progress {
			answers += len(progress.Attempts)
		}
		cards[card.Concept] = struct {
			status   string
			sources  int
			answers  int
			altStems int
		}{string(card.Status), len(card.Sources), answers, len(card.AltStems)}
	}

	gmp, ok := cards["go-scheduling"]
	if !ok {
		t.Fatal("merged GMP card missing from queue")
	}
	if gmp.status != "active" || gmp.sources != 1 {
		t.Fatalf("GMP card after partial source loss = %+v", gmp)
	}
	if gmp.answers != 10 {
		t.Fatalf("merged answers = %d, want 10 (history from all 5 phrasing cards)", gmp.answers)
	}
	if gmp.altStems != 4 {
		t.Fatalf("alt stems = %d, want 4 alternative phrasings", gmp.altStems)
	}
	if len(merge.MergedIDs) != 1 || merge.MergedIDs[0] != "cand-4-p1" {
		t.Fatalf("cross-material merged ids = %v, want the runtime-internals card", merge.MergedIDs)
	}
	if gmp.altStems == 0 {
		t.Fatal("alternative phrasings from duplicate were dropped")
	}

	// sysmon only existed in the removed material: suspended, history intact.
	sysmon := cards["sysmon"]
	if sysmon.status != "orphaned" || sysmon.sources != 0 {
		t.Fatalf("sysmon should be orphaned with no sources: %+v", sysmon)
	}
	if sysmon.answers != 4 {
		t.Fatalf("orphaned history = %d, want 4 attempts retained", sysmon.answers)
	}

	// New v2 fact enters the queue.
	if _, ok := cards["channel-block"]; !ok {
		t.Fatal("new v2 fact was not added to the queue")
	}

	// The three required JSON sections must all be populated together.
	if len(rep.OrphanDecisions) == 0 {
		t.Fatal("orphan decisions missing from JSON")
	}
	if len(rep.ProgressSnapshots) != len(rep.StudyQueue) {
		t.Fatal("every card needs a progress snapshot")
	}
	var snapshotAnswers int
	for _, snap := range rep.ProgressSnapshots {
		snapshotAnswers += snap.AnswerCount
		if snap.CardID == "" || snap.Status == "" {
			t.Fatalf("incomplete snapshot: %+v", snap)
		}
	}
	if snapshotAnswers < 6 {
		t.Fatalf("snapshot answer total = %d, history was lost", snapshotAnswers)
	}
}
