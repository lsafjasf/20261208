package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"coursetrans"
)

func main() {
	outDir := flag.String("out", "data", "directory for JSON outputs")
	flag.Parse()

	if err := run(*outDir); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	anchorsPath := outDir + "/term_anchors.json"
	rollbackPath := outDir + "/rollback_results.json"
	statePath := outDir + "/workflow_state.json"

	v1, v2, err := coursetrans.MockMaterials()
	if err != nil {
		return err
	}
	book := coursetrans.MockSenseBook()
	glossary := coursetrans.NewGlossary(book)
	workflow := coursetrans.NewWorkflow(glossary, book)

	fmt.Println("== v1: translate revision", v1.Version, "==")
	workflow.TranslateRevision(v1)
	printSegments(workflow)

	fmt.Println("\n== lock term anchors: bank#0, spring scale#0 ==")
	if _, err := glossary.LockTerm("bank", 0); err != nil {
		return err
	}
	if _, err := glossary.LockTerm("spring scale", 0); err != nil {
		return err
	}
	workflow.TranslateRevision(v1)
	if err := glossary.SaveAnchors(anchorsPath, v1.Version); err != nil {
		return err
	}
	printSegments(workflow)

	fmt.Println("\n== publish quizzes on v1 (answers frozen) ==")
	published := workflow.PublishQuizzes()
	for _, quiz := range published {
		fmt.Printf("  published %s@%s answer=%q\n", quiz.AnchorID, quiz.Version, quiz.Answer)
	}

	fmt.Println("\n== batch proofreading rounds 1 and 2 ==")
	before, _ := glossary.Anchor("bank")
	workflow.ProofreadRound(1)
	round1 := snapshotTranslations(workflow)
	workflow.ProofreadRound(2)
	round2 := snapshotTranslations(workflow)
	after, _ := glossary.Anchor("bank")
	fmt.Printf("  bank anchor unchanged across rounds: %v (%s -> %s)\n",
		before.LockedZh == after.LockedZh, before.LockedZh, after.LockedZh)
	fmt.Println("  unlocked 'spring' changes between rounds:",
		round1["a1"] != round2["a1"])

	fmt.Println("\n== apply source revision v2 (LCS selects affected only) ==")
	changes := workflow.ApplyRevision(v2)
	for _, change := range changes {
		fmt.Printf("  %s %s\n", change.AnchorID, change.Kind)
	}
	printSegments(workflow)

	fmt.Println("\n== published quizzes after v2 (deleted quiz keeps old answer) ==")
	for _, quiz := range workflow.Published() {
		fmt.Printf("  %s@%s source_deleted=%v answer=%q\n",
			quiz.AnchorID, quiz.Version, quiz.SourceDeleted, quiz.Answer)
	}

	fmt.Println("\n== relock spring#1, then manual rollback ==")
	springBefore, _ := glossary.Anchor("spring")
	if _, err := glossary.LockTerm("spring", 1); err != nil {
		return err
	}
	if err := glossary.SaveAnchors(anchorsPath, v2.Version); err != nil {
		return err
	}
	springLocked, _ := glossary.Anchor("spring")
	fmt.Printf("  spring locked as %q (history depth %d)\n",
		springLocked.LockedZh, glossary.HistoryDepth())

	result, err := glossary.RollbackAndRecord(anchorsPath, rollbackPath, v2.Version)
	if err != nil {
		return err
	}
	springAfter, springExists := glossary.Anchor("spring")
	fmt.Printf("  rollback success=%v; spring anchor exists=%v history=%d->%d\n",
		result.Success, springExists, result.RestoredFrom, result.RestoredTo)
	if springExists {
		fmt.Printf("  spring restored to %q\n", springAfter.LockedZh)
	}

	_ = springBefore
	return writeJSON(statePath, buildState(workflow, changes, round1, round2))
}

func snapshotTranslations(w *coursetrans.Workflow) map[string]string {
	out := make(map[string]string)
	for _, seg := range w.Table().List() {
		out[seg.AnchorID] = seg.Translation
	}
	return out
}

func printSegments(w *coursetrans.Workflow) {
	for _, seg := range w.Table().List() {
		fmt.Printf("  %s [%s] %s\n", seg.AnchorID, seg.Status, seg.Translation)
	}
}

type workflowState struct {
	Version       string                      `json:"version"`
	Segments      []*coursetrans.Segment      `json:"segments"`
	Changes       []coursetrans.Change        `json:"changes"`
	Published     []coursetrans.PublishedQuiz `json:"published_quizzes"`
	ProofRound1   map[string]string           `json:"proof_round_1"`
	ProofRound2   map[string]string           `json:"proof_round_2"`
	SharedVersion string                      `json:"examples_and_quizzes_share_version"`
}

func buildState(w *coursetrans.Workflow, changes []coursetrans.Change,
	round1, round2 map[string]string,
) workflowState {
	current := w.Current()
	return workflowState{
		Version:       current.Version,
		Segments:      w.Table().List(),
		Changes:       changes,
		Published:     w.Published(),
		ProofRound1:   round1,
		ProofRound2:   round2,
		SharedVersion: current.Version,
	}
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
