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

func TestRevocationCreatesNewLockedVersion(t *testing.T) {
	ctx, engine, base, shocks := newTestEngine(t)
	const curve = "c4"

	if _, err := engine.CreateBaseline(ctx, curve, 6); err != nil {
		t.Fatal(err)
	}
	obs := mock.BuildObservations(base, 6, shocks)
	if _, err := engine.IngestObservation(ctx, curve, obs[0]); err != nil {
		t.Fatal(err)
	}
	pre, _ := engine.Latest(ctx, curve)

	locked, approval, err := engine.ApproveAdjustment(
		ctx, curve, domain.Interval{Lower: 410, Upper: 610}, "tester", "approve")
	if err != nil {
		t.Fatal(err)
	}

	revoked, rec, err := engine.RevokeApproval(ctx, approval.ID, "tester", "rollback")
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if !revoked.Locked || revoked.Source != domain.SourceRevocation {
		t.Fatalf("revocation must be a new locked version, got %+v", revoked)
	}
	if revoked.Version <= locked.Version {
		t.Fatal("revocation must append a strictly newer version")
	}
	if revoked.ParentVersion != locked.Version {
		t.Fatalf("revocation must inherit locked v%d, got parent v%d",
			locked.Version, revoked.ParentVersion)
	}
	if revoked.Interval != pre.Interval {
		t.Fatalf("revocation restores pre-approval interval %v, got %v",
			pre.Interval, revoked.Interval)
	}
	if !rec.Revoked || rec.RevokeVersion != revoked.Version {
		t.Fatal("approval record must carry revocation trace")
	}

	// 撤销后仍锁定：观测不能改动曲线。
	res, err := engine.IngestObservation(ctx, curve, obs[1])
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated {
		t.Fatal("curve stays locked after revocation")
	}

	if _, _, err := engine.RevokeApproval(ctx, approval.ID, "x", "again"); err == nil {
		t.Fatal("revoking twice must fail")
	}
}

func TestPersistenceAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "data")
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	shocks := mock.NewSource(base).DefaultShocks()

	st1 := store.New(dir)
	if err := st1.Load(ctx); err != nil {
		t.Fatal(err)
	}
	e1 := forecast.NewEngine(st1, shocks).WithClock(func() time.Time { return base })
	if _, err := e1.CreateBaseline(ctx, "persist-curve", 5); err != nil {
		t.Fatal(err)
	}
	obs := mock.BuildObservations(base, 5, shocks)
	if _, err := e1.IngestObservation(ctx, "persist-curve", obs[0]); err != nil {
		t.Fatal(err)
	}

	st2 := store.New(dir)
	if err := st2.Load(ctx); err != nil {
		t.Fatalf("reload: %v", err)
	}
	e2 := forecast.NewEngine(st2, shocks)
	latest, err := e2.Latest(ctx, "persist-curve")
	if err != nil {
		t.Fatalf("curve missing after restart: %v", err)
	}
	if latest.Source != domain.SourceObservation || latest.Version != 2 {
		t.Fatalf("unexpected latest after restart: %+v", latest)
	}
	if len(st2.LineageOf(ctx, "persist-curve")) != 2 {
		t.Fatal("lineage entries must survive restart")
	}
}

func TestCompareVersionQuantifiesHypothesisVsActual(t *testing.T) {
	ctx, engine, base, shocks := newTestEngine(t)
	const curve = "c5"

	if _, err := engine.CreateBaseline(ctx, curve, 8); err != nil {
		t.Fatal(err)
	}
	obs := mock.BuildObservations(base, 8, shocks)
	baseline, _ := engine.Latest(ctx, curve)
	for _, o := range obs {
		if _, err := engine.IngestObservation(ctx, curve, o); err != nil {
			t.Fatal(err)
		}
	}

	report, err := engine.CompareVersion(ctx, baseline.Version)
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if report.ComparedPoints != 8 {
		t.Fatalf("want 8 compared points, got %d", report.ComparedPoints)
	}
	if report.MAE <= 0 {
		t.Fatal("shocks should create a non-zero MAE vs baseline")
	}
	breach := 0
	for _, p := range report.Points {
		if !p.WithinBand {
			breach++
		}
	}
	if breach != report.BandBreaches {
		t.Fatalf("band breach count mismatch: %d vs %d", breach, report.BandBreaches)
	}
}
