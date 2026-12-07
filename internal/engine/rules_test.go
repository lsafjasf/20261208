package engine

import (
	"testing"

	"snapstudy/internal/domain"
)

func TestConflictTrendReplayedInLocalMock(t *testing.T) {
	sc := MockScenario{
		Name:   "reversal",
		Metric: "m1",
		First: []MockPoint{
			{0, 1}, {1, 2}, {2, 3},
		},
		Second: []MockPoint{
			{3, 2}, {4, 1}, {5, 0},
		},
	}
	res, err := ReplayMock(sc)
	if err != nil {
		t.Fatal(err)
	}
	if res.FirstTrend.Direction != domain.Up || res.SecondTrend.Direction != domain.Down {
		t.Fatalf("trend reversal not detected: %+v", res)
	}
	if len(res.Conflicts) != 1 {
		t.Fatalf("want 1 conflict event, got %d", len(res.Conflicts))
	}
	if res.ReportCount != 2 {
		t.Fatalf("mock must produce two report versions, got %d", res.ReportCount)
	}
}

func TestSnapshotVerificationDetectsNoDrift(t *testing.T) {
	eng, _, base := newTestEngine(t)
	win := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 10)}
	if _, err := eng.AddSlice("m1", win, pts(base, [2]float64{0, 1}, [2]float64{1, 2}), src()); err != nil {
		t.Fatal(err)
	}
	snap, err := eng.FreezeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	problems, err := eng.VerifySnapshot(snap.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("clean snapshot should verify, got %v", problems)
	}
}

func TestRevisionsAreAppendOnlyAndInSliceJSON(t *testing.T) {
	eng, st, base := newTestEngine(t)
	win := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 10)}
	sl, err := eng.AddSlice("m1", win, pts(base, [2]float64{0, 1}, [2]float64{1, 2}), src())
	if err != nil {
		t.Fatal(err)
	}
	rev, err := eng.Revise(sl.ID, "analyst@x", "typo fix", base.AddDate(0, 0, 1), 20)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadSlice(sl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Revisions) != 1 || loaded.Revisions[0].ID != rev.ID {
		t.Fatalf("revision not stored inside slice JSON: %+v", loaded.Revisions)
	}
	if loaded.Revisions[0].OldValue == nil || *loaded.Revisions[0].OldValue != 2 {
		t.Fatal("revision must retain the old value")
	}
	tr := Trend(loaded, win)
	if tr.Direction != domain.Up || tr.N != 2 {
		t.Fatalf("revised value should feed trend: %+v", tr)
	}

	if _, err := eng.Revise(sl.ID, "analyst@x", "second correction", base.AddDate(0, 0, 1), 30); err != nil {
		t.Fatal(err)
	}
	loaded2, _ := st.LoadSlice(sl.ID)
	if len(loaded2.Revisions) != 2 {
		t.Fatal("revisions must be append-only")
	}
}

func TestAppendRejectsOverlappingTimestamps(t *testing.T) {
	eng, _, base := newTestEngine(t)
	win := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 10)}
	sl, err := eng.AddSlice("m1", win, pts(base, [2]float64{0, 1}), src())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.AppendSlice(sl.ID, pts(base, [2]float64{0, 9}), src()); err == nil {
		t.Fatal("new samples must not overwrite an existing timestamp")
	}
}

func TestConflictStatusAndCarryForward(t *testing.T) {
	eng, st, base := newTestEngine(t)
	win := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 30)}
	otherWin := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 20)}

	a, err := eng.AddSlice("up-metric", win, pts(base, [2]float64{0, 1}, [2]float64{1, 3}), src())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.AddSlice("stable-metric", otherWin, pts(base, [2]float64{0, 5}, [2]float64{1, 5}), src()); err != nil {
		t.Fatal(err)
	}
	snap1, err := eng.FreezeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	r1, _, err := eng.BuildReport(snap1.ID, "v1")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := eng.AppendSlice(a.ID, pts(base, [2]float64{2, 2}, [2]float64{3, 0}), src()); err != nil {
		t.Fatal(err)
	}
	snap2, err := eng.FreezeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	r2, conflicts, err := eng.BuildReport(snap2.ID, "v2")
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 {
		t.Fatalf("expected conflict, got %v", conflicts)
	}
	if len(r2.ClaimIDs) != len(r1.ClaimIDs)+1 {
		t.Fatalf("r2 must carry all prior claims plus one re-evaluated claim: %v", r2.ClaimIDs)
	}
	for _, oldID := range r1.ClaimIDs {
		if !contains(r2.ClaimIDs, oldID) {
			t.Fatalf("prior claim %s missing from new report", oldID)
		}
	}
	var conflicted int
	for _, cid := range r2.ClaimIDs {
		c, _ := st.LoadClaim(cid)
		if c.Status == domain.Conflicted {
			conflicted++
		}
	}
	if conflicted != 1 {
		t.Fatalf("want 1 conflicted claim, got %d", conflicted)
	}
	if len(r1.ClaimIDs) != 2 {
		t.Fatal("v1 report must stay immutable")
	}
}
