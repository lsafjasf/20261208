package forecast_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"loadforecast/internal/domain"
	"loadforecast/internal/forecast"
	"loadforecast/internal/mock"
	"loadforecast/internal/store"
)

func newTestEngine(t *testing.T) (context.Context, *forecast.Engine, time.Time, []mock.LoadShock) {
	t.Helper()
	ctx := context.Background()
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	shocks := mock.NewSource(base).DefaultShocks()
	st := store.New(filepath.Join(t.TempDir(), "data"))
	if err := st.Load(ctx); err != nil {
		t.Fatalf("load store: %v", err)
	}
	engine := forecast.NewEngine(st, shocks).WithClock(func() time.Time { return base })
	return ctx, engine, base, shocks
}

func TestObservationUpdatesOnlyUnlockedCurve(t *testing.T) {
	ctx, engine, base, shocks := newTestEngine(t)
	const curve = "c1"

	baseline, err := engine.CreateBaseline(ctx, curve, 6)
	if err != nil {
		t.Fatalf("create baseline: %v", err)
	}
	if baseline.Locked {
		t.Fatal("baseline must be unlocked")
	}

	obs := mock.BuildObservations(base, 6, shocks)
	first, err := engine.IngestObservation(ctx, curve, obs[1])
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	if !first.Updated || first.NewVersion != baseline.Version+1 {
		t.Fatalf("unlocked curve should produce a new version, got %+v", first)
	}
	updated, _ := engine.Latest(ctx, curve)
	if updated.ParentVersion != baseline.Version {
		t.Fatalf("new version must inherit parent v%d, got parent v%d",
			baseline.Version, updated.ParentVersion)
	}
	if updated.Points[1].Value != obs[1].ActualMW {
		t.Fatalf("observed point should equal actual %v, got %v",
			obs[1].ActualMW, updated.Points[1].Value)
	}
	if updated.Points[0].Value != baseline.Points[0].Value {
		t.Fatal("unobserved point must remain inherited from parent")
	}
}

func TestLockedCurveRejectsObservationMutation(t *testing.T) {
	ctx, engine, base, shocks := newTestEngine(t)
	const curve = "c2"

	if _, err := engine.CreateBaseline(ctx, curve, 6); err != nil {
		t.Fatal(err)
	}
	pre, _ := engine.Latest(ctx, curve)
	locked, _, err := engine.ApproveAdjustment(
		ctx, curve, domain.Interval{Lower: 400, Upper: 620}, "tester", "lock")
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if !locked.Locked {
		t.Fatal("approval must lock the curve")
	}

	obs := mock.BuildObservations(base, 6, shocks)
	res, err := engine.IngestObservation(ctx, curve, obs[2])
	if err != nil {
		t.Fatalf("ingest on locked curve: %v", err)
	}
	if res.Updated {
		t.Fatal("locked curve must not create a new version")
	}
	latest, _ := engine.Latest(ctx, curve)
	if latest.Version != locked.Version {
		t.Fatalf("locked version must stay current, got v%d want v%d",
			latest.Version, locked.Version)
	}
	if latest.ParentVersion != pre.Version {
		t.Fatal("locked version lineage must point to its pre-approval parent")
	}
}

func TestApprovalKeepsBeforeAndAfterIntervals(t *testing.T) {
	ctx, engine, _, _ := newTestEngine(t)
	const curve = "c3"

	baseline, err := engine.CreateBaseline(ctx, curve, 4)
	if err != nil {
		t.Fatal(err)
	}
	newBand := domain.Interval{Lower: 300, Upper: 700}
	locked, approval, err := engine.ApproveAdjustment(
		ctx, curve, newBand, "tester", "manual band")
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approval.BeforeInterval != baseline.Interval {
		t.Fatalf("before interval %v want %v", approval.BeforeInterval, baseline.Interval)
	}
	if approval.AfterInterval != newBand || locked.Interval != newBand {
		t.Fatal("after interval must be persisted on approval and version")
	}

	if _, _, err := engine.ApproveAdjustment(
		ctx, curve, domain.Interval{Lower: 9, Upper: 1}, "x", "bad"); err == nil {
		t.Fatal("invalid interval must be rejected")
	}
}
