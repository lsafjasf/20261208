package candidates_test

import (
	"strings"
	"testing"

	"archiveentity/internal/archive"
	"archiveentity/internal/candidates"
	"archiveentity/internal/mockdata"
	"archiveentity/internal/model"
	"archiveentity/internal/store"
)

func candidateState(t *testing.T) *model.State {
	t.Helper()
	svc := archive.New(store.New(t.TempDir() + "/archive.json"))
	if _, err := svc.Init(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Import(mockdata.ReplayJSON, "mock"); err != nil {
		t.Fatal(err)
	}
	var st *model.State
	if err := svc.Store.Read(func(s *model.State) error { st = s; return nil }); err != nil {
		t.Fatal(err)
	}
	return st
}

func find(cs []candidates.Candidate, a, b string) *candidates.Candidate {
	for i := range cs {
		if cs[i].EntityIDs[0] == a && cs[i].EntityIDs[1] == b {
			return &cs[i]
		}
		if cs[i].EntityIDs[0] == b && cs[i].EntityIDs[1] == a {
			return &cs[i]
		}
	}
	return nil
}

func TestCandidatesAreHintsWithSignals(t *testing.T) {
	st := candidateState(t)
	cs := candidates.Generate(st, candidates.Filter{Kind: "person", Name: "李伟"})
	if len(cs) == 0 {
		t.Fatal("expected same-name candidates")
	}
	for _, c := range cs {
		if !c.Hint {
			t.Fatalf("candidate is not marked as hint: %+v", c)
		}
		if !c.Traceable {
			t.Fatalf("mock sources should be traceable: %+v", c)
		}
		if len(c.Reasons) == 0 || len(c.Signals) == 0 {
			t.Fatalf("candidate lacks reasons/signals: %+v", c)
		}
	}
	strong := find(cs, "ent-r-liwei-1912-teacher", "ent-r-liwei-1914-roster")
	if strong == nil || strong.Assessment != "strong_hint" {
		t.Fatalf("strong candidate missing: %+v", strong)
	}
	distinct := find(cs, "ent-r-liwei-1912-teacher", "ent-r-liwei-1982-engineer")
	if distinct == nil || distinct.Assessment != "likely_distinct" {
		t.Fatalf("cross-era candidate missing: %+v", distinct)
	}
	for _, sig := range distinct.Signals {
		if sig.Type == "time_gap" && !strings.Contains(sig.Detail, "gap") {
			t.Fatalf("unexpected gap signal: %+v", sig)
		}
	}

	places := candidates.Generate(st, candidates.Filter{Kind: "place", Name: "朝阳"})
	if len(places) != 3 {
		t.Fatalf("Chaoyang pairs=%d want 3", len(places))
	}
}

func TestUntraceableSourceMakesCandidateHintOnly(t *testing.T) {
	st := candidateState(t)
	for i := range st.Sources {
		if st.Sources[i].ID == "src-shuntian-edu" {
			st.Sources[i].Citation = ""
		}
	}
	cs := candidates.Generate(st, candidates.Filter{Name: "李伟"})
	found := false
	for _, c := range cs {
		if c.Traceable {
			continue
		}
		found = true
		if !c.Hint {
			t.Fatal("untraceable candidate must still be hint-only")
		}
	}
	if !found {
		t.Fatal("expected an untraceable hint")
	}
}
