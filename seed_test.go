package decisionchain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const seedDataDir = "artifacts/demo-data"

var fixedReportTime = time.Date(2026, 12, 8, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))

func loadSeedDataset(t *testing.T) *Dataset {
	t.Helper()
	dataset, err := LoadDir(seedDataDir)
	if err != nil {
		t.Fatalf("LoadDir(%s): %v", seedDataDir, err)
	}
	return dataset
}

func TestSeedValidationMatchesExpectedGraph(t *testing.T) {
	dataset := loadSeedDataset(t)
	report := Validate(dataset, fixedReportTime)
	if !report.OK || report.ErrorCount != 0 || report.WarningCount != 0 || report.IssueCount != 0 {
		t.Fatalf("seed validation should pass: %+v", report.Issues)
	}
	wantCounts := Counts{
		Actions: 6, Adjustments: 3, Candidates: 4, Changes: 31, Decisions: 4,
		Evidence: 4, Issues: 0, Links: 35, Meetings: 3, Overlaps: 1,
		Revocations: 1, Utterances: 15,
	}
	if !reflect.DeepEqual(report.Counts, wantCounts) {
		t.Fatalf("counts = %+v, want %+v", report.Counts, wantCounts)
	}
	if len(report.Overlaps) != 1 {
		t.Fatalf("overlaps = %d, want 1", len(report.Overlaps))
	}
	overlap := report.Overlaps[0]
	if overlap.FirstID != "U-DISC-04" || overlap.SecondID != "U-DISC-05" || overlap.OverlapSeconds != 90 {
		t.Fatalf("unexpected overlap: %+v", overlap)
	}
	if len(report.RevocationChecks) != 1 || !report.RevocationChecks[0].OK {
		t.Fatalf("revocation checks should pass: %+v", report.RevocationChecks)
	}
	impact := report.RevocationChecks[0].Impact
	assertStringSet(t, impact.AffectedDecisionIDs, []string{"DEC-DOC-02", "DEC-FREEZE-01"})
	assertStringSet(t, impact.BasisLostDecisionIDs, []string{"DEC-DOC-02"})
	assertStringSet(t, impact.StoppedActionIDs, []string{"ACT-API-01", "ACT-API-02"})
	assertStringSet(t, impact.ReviewActionIDs, []string{"ACT-DOC-01", "ACT-REL-01"})
	assertStringSet(t, impact.StaleCompletedActionIDs, []string{"ACT-API-03"})
}

func TestSeedReportChainsAndGoldenReport(t *testing.T) {
	dataset := loadSeedDataset(t)
	report := BuildReport(dataset, fixedReportTime)
	wantChainIDs := []string{"DEC-DOC-02", "DEC-FREEZE-01", "DEC-GRAY-03", "DEC-TRACE-01"}
	if got := chainIDs(report); !reflect.DeepEqual(got, wantChainIDs) {
		t.Fatalf("chain order = %v, want %v", got, wantChainIDs)
	}
	chains := chainMap(report)

	assertUtteranceIDs(t, chains["DEC-DOC-02"], []string{"U-DISC-14", "U-DISC-15"})
	assertUtteranceIDs(t, chains["DEC-FREEZE-01"], []string{"U-DISC-02", "U-DISC-03", "U-DISC-10"})
	assertUtteranceIDs(t, chains["DEC-GRAY-03"], []string{"U-DISC-11", "U-DISC-13"})
	assertUtteranceIDs(t, chains["DEC-TRACE-01"], []string{"U-DISC-08", "U-DISC-06"})

	assertActionIDs(t, chains["DEC-DOC-02"], []string{"ACT-DOC-01", "ACT-REL-01"})
	assertActionIDs(t, chains["DEC-FREEZE-01"], []string{"ACT-API-01", "ACT-API-02", "ACT-API-03"})
	assertActionIDs(t, chains["DEC-GRAY-03"], nil)
	assertActionIDs(t, chains["DEC-TRACE-01"], []string{"ACT-TRC-01"})

	doc := chains["DEC-DOC-02"]
	assertRefIDs(t, doc.DependsOn, []string{"DEC-FREEZE-01"})
	freeze := chains["DEC-FREEZE-01"]
	assertRefIDs(t, freeze.DependentDecisions, []string{"DEC-DOC-02"})
	assertRefIDs(t, freeze.ReplacedBy, []string{"DEC-GRAY-03"})
	gray := chains["DEC-GRAY-03"]
	assertRefIDs(t, gray.Replaces, []string{"DEC-FREEZE-01"})

	var api02 *ChainAction
	for i := range freeze.Actions {
		if freeze.Actions[i].Action.ID == "ACT-API-02" {
			api02 = &freeze.Actions[i]
		}
	}
	if api02 == nil {
		t.Fatal("ACT-API-02 missing from FREEZE chain")
	}
	assertStringSet(t, api02.DeadlineEvidenceIDs, []string{"EV-GRAY-05", "EV-MIG-04"})

	goldenRaw, err := os.ReadFile(filepath.Join(seedDataDir, "report.json"))
	if err != nil {
		t.Fatalf("read golden report: %v", err)
	}
	var golden Report
	if err := json.Unmarshal(goldenRaw, &golden); err != nil {
		t.Fatalf("decode golden report: %v", err)
	}
	if !reflect.DeepEqual(report.Counts, golden.Counts) {
		t.Fatalf("generated counts differ from golden: %+v vs %+v", report.Counts, golden.Counts)
	}
	if !reflect.DeepEqual(report.Overlaps, golden.Overlaps) {
		t.Fatalf("generated overlaps differ from golden")
	}
	if got := chainIDsFromGolden(golden); !reflect.DeepEqual(got, wantChainIDs) {
		t.Fatalf("golden chain order = %v", got)
	}
}

func TestOverlapBoundariesAndDeterministicDrill(t *testing.T) {
	seed := loadSeedDataset(t)
	seedOverlaps, err := DetectOverlaps(seed.Meetings)
	if err != nil {
		t.Fatal(err)
	}
	if len(seedOverlaps) != 1 || seedOverlaps[0].OverlapSeconds != 90 {
		t.Fatalf("seed overlap = %+v", seedOverlaps)
	}

	byCase := map[string][]Overlap{}
	for _, meeting := range mockOverlapMeetings() {
		overlaps, err := DetectOverlaps([]Meeting{meeting})
		if err != nil {
			t.Fatal(err)
		}
		byCase[meeting.ID] = overlaps
	}
	if len(byCase["MOCK-OVERLAP-NESTED"]) != 1 || byCase["MOCK-OVERLAP-NESTED"][0].OverlapSeconds != 60 {
		t.Fatalf("nested overlap = %+v", byCase["MOCK-OVERLAP-NESTED"])
	}
	if len(byCase["MOCK-OVERLAP-TOUCHING"]) != 0 {
		t.Fatalf("touching intervals should not overlap: %+v", byCase["MOCK-OVERLAP-TOUCHING"])
	}
	if len(byCase["MOCK-OVERLAP-PARALLEL"]) != 1 || byCase["MOCK-OVERLAP-PARALLEL"][0].OverlapSeconds != 40 {
		t.Fatalf("parallel overlap = %+v", byCase["MOCK-OVERLAP-PARALLEL"])
	}

	first := RunOverlapDrill(seed, fixedReportTime)
	second := RunOverlapDrill(seed, fixedReportTime)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("overlap drill must be deterministic")
	}
	if first.Summary.FailedAssertions != 0 {
		t.Fatalf("drill has failed assertions: %+v", first.Summary)
	}
}

func chainIDs(report Report) []string {
	result := make([]string, 0, len(report.Chains))
	for _, chain := range report.Chains {
		result = append(result, chain.Decision.ID)
	}
	return result
}

func chainMap(report Report) map[string]Chain {
	result := map[string]Chain{}
	for _, chain := range report.Chains {
		result[chain.Decision.ID] = chain
	}
	return result
}

func chainIDsFromGolden(report Report) []string { return chainIDs(report) }

func assertUtteranceIDs(t *testing.T, chain Chain, want []string) {
	t.Helper()
	got := make([]string, 0, len(chain.SourceUtterances))
	for _, utterance := range chain.SourceUtterances {
		got = append(got, utterance.ID)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s utterances = %v, want %v", chain.Decision.ID, got, want)
	}
}

func assertActionIDs(t *testing.T, chain Chain, want []string) {
	t.Helper()
	got := make([]string, 0, len(chain.Actions))
	for _, item := range chain.Actions {
		got = append(got, item.Action.ID)
	}
	if len(got) != len(want) {
		t.Fatalf("%s actions = %v, want %v", chain.Decision.ID, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s actions = %v, want %v", chain.Decision.ID, got, want)
		}
	}
}

func assertRefIDs(t *testing.T, refs []DecisionRef, want []string) {
	t.Helper()
	got := make([]string, 0, len(refs))
	for _, ref := range refs {
		got = append(got, ref.ID)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("refs = %v, want %v", got, want)
	}
}

func assertStringSet(t *testing.T, got, want []string) {
	t.Helper()
	if !sameStringSet(got, want) {
		t.Fatalf("string set = %v, want %v", got, want)
	}
}
