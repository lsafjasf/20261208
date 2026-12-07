package engine

import (
	"testing"
	"time"

	"snapstudy/internal/domain"
	"snapstudy/internal/store"
)

func newTestEngine(t *testing.T) (*Engine, *store.Store, time.Time) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cur := base
	eng := New(st).WithClock(func() time.Time {
		cur = cur.Add(time.Hour)
		return cur
	})
	return eng, st, base
}

func pts(base time.Time, pairs ...[2]float64) []domain.Point {
	out := make([]domain.Point, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, domain.Point{
			T: base.AddDate(0, 0, int(p[0])),
			V: p[1],
		})
	}
	return out
}

func src() domain.Source {
	return domain.Source{
		Kind:      "test",
		Locator:   "fixture://metric-a",
		FetchedAt: time.Now().UTC(),
	}
}

func TestSnapshotClaimAndReportBoundTogether(t *testing.T) {
	eng, st, base := newTestEngine(t)
	win := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 30)}
	sl, err := eng.AddSlice("m1", win, pts(base, [2]float64{0, 1}, [2]float64{1, 2}, [2]float64{2, 4}), src())
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.FreezeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	report, _, err := eng.BuildReport(snap.ID, "v1")
	if err != nil {
		t.Fatal(err)
	}
	claim, err := st.LoadClaim(report.ClaimIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if claim.SnapshotID != snap.ID || claim.SliceID != sl.ID {
		t.Fatalf("claim not bound to snapshot/slice: %+v", claim)
	}
	if claim.Method != MethodName || !sameWindow(claim.Window, win) {
		t.Fatalf("method/window not pinned: %+v", claim)
	}
	if claim.Trend.Direction != domain.Up {
		t.Fatalf("want up trend, got %s", claim.Trend.Direction)
	}
}

func TestNewSamplesCreateNewReportAndDoNotBackfill(t *testing.T) {
	eng, st, base := newTestEngine(t)
	win := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 30)}
	v1, err := eng.AddSlice("m1", win, pts(base, [2]float64{0, 1}, [2]float64{1, 2}), src())
	if err != nil {
		t.Fatal(err)
	}
	snap1, err := eng.FreezeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	r1, _, err := eng.BuildReport(snap1.ID, "first")
	if err != nil {
		t.Fatal(err)
	}

	v2, err := eng.AppendSlice(v1.ID, pts(base, [2]float64{2, 5}, [2]float64{3, 9}), src())
	if err != nil {
		t.Fatal(err)
	}
	if v2.Version != 2 || v2.Supersedes != v1.ID {
		t.Fatalf("version chain broken: %+v", v2)
	}
	snap2, err := eng.FreezeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	r2, _, err := eng.BuildReport(snap2.ID, "second")
	if err != nil {
		t.Fatal(err)
	}
	if r1.ID == r2.ID || r2.Version != 2 {
		t.Fatalf("report must be a new version: %+v %+v", r1, r2)
	}
	oldReport, _ := st.LoadReport(r1.ID)
	if len(oldReport.ClaimIDs) != 1 {
		t.Fatal("old report was rewritten: backfill detected")
	}
}

func TestWithdrawalInvalidatesClaimButKeepsHistory(t *testing.T) {
	eng, st, base := newTestEngine(t)
	win := domain.TimeWindow{Start: base, End: base.AddDate(0, 0, 30)}
	sl, err := eng.AddSlice("m1", win, pts(base, [2]float64{0, 1}, [2]float64{1, 3}), src())
	if err != nil {
		t.Fatal(err)
	}
	snap1, err := eng.FreezeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	r1, _, err := eng.BuildReport(snap1.ID, "first")
	if err != nil {
		t.Fatal(err)
	}
	claimID := r1.ClaimIDs[0]

	if err := eng.Withdraw(sl.ID, "source retracted"); err != nil {
		t.Fatal(err)
	}
	snap2, err := eng.FreezeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap2.SliceOrder) != 0 {
		t.Fatal("withdrawn slice must not enter a new snapshot")
	}
	r2, _, err := eng.BuildReport(snap2.ID, "after withdrawal")
	if err != nil {
		t.Fatal(err)
	}

	claim, err := st.LoadClaim(claimID)
	if err != nil {
		t.Fatal(err)
	}
	if claim.Status != domain.Invalidated {
		t.Fatalf("want invalidated, got %s", claim.Status)
	}
	if claim.Trend.Direction != domain.Up {
		t.Fatal("original numbers must be preserved, not re-estimated")
	}
	if _, err := st.LoadSlice(sl.ID); err != nil {
		t.Fatalf("withdrawn slice history must remain on disk: %v", err)
	}
	if len(r2.ClaimIDs) != 1 || r2.ClaimIDs[0] != claimID {
		t.Fatal("new report should still reference the historical (invalidated) claim")
	}
}
