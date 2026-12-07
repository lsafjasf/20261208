package explain

import (
	"testing"

	"attribution/internal/aggregate"
	"attribution/internal/domain"
	"attribution/internal/mockdata"
)

func expByCause(exps []domain.Explanation, cause string) domain.Explanation {
	for _, e := range exps {
		if e.Cause == cause {
			return e
		}
	}
	return domain.Explanation{}
}

// signalNumber reads a signal map value regardless of whether it was stored
// as int (counts) or float64 (amounts).
func signalNumber(ex domain.Explanation, key string) float64 {
	switch v := ex.Signals[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	default:
		return -1e9
	}
}

func snapshotFor(window string, records []domain.Record, calibers []domain.Caliber) domain.Snapshot {
	cal := aggregate.ActiveCaliber(calibers, window, "gmv")
	return domain.Snapshot{WindowID: window, Metric: "gmv", CaliberID: cal.ID, Agg: aggregate.Build(window, "gmv", cal, records)}
}

func TestOrderedExplanationsFollowBatchOrder(t *testing.T) {
	exps := Build(Input{
		WindowID: "2026-12-06", Metric: "gmv", Baseline: 12000,
		Snapshot: snapshotFor("2026-12-06", mockdata.InitialBatch().Records, mockdata.Calibers()),
		Calibers: mockdata.Calibers(), Evidence: mockdata.InitialEvidence(),
		Records: mockdata.InitialBatch().Records,
	})
	if len(exps) != 4 {
		t.Fatalf("len(explanations) = %d, want 4", len(exps))
	}
	for i, cause := range domain.CauseOrder {
		if exps[i].Seq != i+1 || exps[i].Cause != cause {
			t.Fatalf("slot %d = seq %d cause %s, want seq %d cause %s", i, exps[i].Seq, exps[i].Cause, i+1, cause)
		}
	}
}

func Test1206BeforeBackfillMatchesFirstRun(t *testing.T) {
	records := mockdata.InitialBatch().Records
	calibers := mockdata.Calibers()
	exps := Build(Input{
		WindowID: "2026-12-06", Metric: "gmv", Baseline: 12000,
		Snapshot: snapshotFor("2026-12-06", records, calibers),
		Calibers: calibers, Evidence: mockdata.InitialEvidence(), Records: records,
	})

	late := expByCause(exps, domain.CauseLateData)
	if late.Status != domain.StatusGap || late.Confidence != 0.2 || late.Impact != -4800 {
		t.Fatalf("before late = %+v", late)
	}
	if len(late.EvidenceIDs) != 0 || late.Signals["late_record_count"] != 0 {
		t.Fatalf("before late must have no evidence and zero late signals: %+v", late)
	}
	biz := expByCause(exps, domain.CauseBusiness)
	if biz.Status != domain.StatusSignal || biz.Confidence != 0.4 || biz.Impact != -4800 {
		t.Fatalf("before business = %+v", biz)
	}
	if PrimaryCause(exps) != domain.CauseBusiness {
		t.Fatalf("primary = %s, want business_fluctuation", PrimaryCause(exps))
	}
}

func Test1206AfterBackfillSideBySide(t *testing.T) {
	records := append(mockdata.InitialBatch().Records, mockdata.LateBatch().Records...)
	calibers := mockdata.Calibers()
	prior := &domain.Run{RunID: "RUN-0002", Observed: 7200}
	exps := Build(Input{
		WindowID: "2026-12-06", Metric: "gmv", Baseline: 12000,
		Snapshot: snapshotFor("2026-12-06", records, calibers),
		PriorRun: prior, Calibers: calibers, Evidence: mockdata.Evidence(), Records: records,
	})

	late := expByCause(exps, domain.CauseLateData)
	if late.Status != domain.StatusSupported || late.Confidence != 0.95 {
		t.Fatalf("after late status/conf = %s/%v", late.Status, late.Confidence)
	}
	if late.Impact != 4800 || late.Direction != "rise" {
		t.Fatalf("after late impact/direction = %v/%s", late.Impact, late.Direction)
	}
	if len(late.EvidenceIDs) != 1 || late.EvidenceIDs[0] != "EV-LATE-RECEIPT-1206" {
		t.Fatalf("after late evidence = %v", late.EvidenceIDs)
	}
	if signalNumber(late, "backfill_delta") != 4800 || signalNumber(late, "late_record_count") != 4 || signalNumber(late, "late_value") != 4800 {
		t.Fatalf("after late signals = %v", late.Signals)
	}
	biz := expByCause(exps, domain.CauseBusiness)
	if biz.Status != domain.StatusGap || biz.Impact != 0 || signalNumber(biz, "business_residual") != 0 {
		t.Fatalf("after business = %+v", biz)
	}
	if PrimaryCause(exps) != domain.CauseLateData {
		t.Fatalf("primary = %s, want late_data", PrimaryCause(exps))
	}
}

func Test1207CaliberBridgePlusMildBusiness(t *testing.T) {
	records := mockdata.InitialBatch().Records
	calibers := mockdata.Calibers()
	exps := Build(Input{
		WindowID: "2026-12-07", Metric: "gmv", Baseline: 12000,
		Snapshot: snapshotFor("2026-12-07", records, calibers),
		Calibers: calibers, Evidence: mockdata.InitialEvidence(), Records: records,
	})

	late := expByCause(exps, domain.CauseLateData)
	if late.Impact != -3200 || late.Status != domain.StatusGap {
		t.Fatalf("12-07 late = %+v", late)
	}
	cal := expByCause(exps, domain.CauseCaliberAdjust)
	if cal.Status != domain.StatusSupported || cal.Confidence != 0.92 || cal.Impact != -2400 {
		t.Fatalf("12-07 caliber = %+v", cal)
	}
	if cal.EvidenceIDs[0] != "EV-CAL-NOTICE-1207" || cal.RequiredSource != "caliber_registry" {
		t.Fatalf("12-07 caliber evidence/source = %v/%s", cal.EvidenceIDs, cal.RequiredSource)
	}
	if signalNumber(cal, "previous_caliber_value") != 11200 || signalNumber(cal, "active_caliber_value") != 8800 || signalNumber(cal, "caliber_delta") != -2400 {
		t.Fatalf("12-07 caliber signals = %v", cal.Signals)
	}
	biz := expByCause(exps, domain.CauseBusiness)
	if biz.Status != domain.StatusSupported || biz.Confidence != 0.62 {
		t.Fatalf("12-07 business status/conf = %s/%v", biz.Status, biz.Confidence)
	}
	if biz.RequiredSource != "analytics_traffic" || biz.Impact != -800 {
		t.Fatalf("12-07 business source/impact = %s/%v", biz.RequiredSource, biz.Impact)
	}
	if signalNumber(biz, "comparable_basis_value") != 11200 || signalNumber(biz, "business_residual") != -800 {
		t.Fatalf("12-07 business signals = %v", biz.Signals)
	}
	if PrimaryCause(exps) != domain.CauseCaliberAdjust {
		t.Fatalf("primary = %s, want caliber_adjustment", PrimaryCause(exps))
	}
}

func Test1205CampaignSupportsBusiness(t *testing.T) {
	records := mockdata.InitialBatch().Records
	calibers := mockdata.Calibers()
	exps := Build(Input{
		WindowID: "2026-12-05", Metric: "gmv", Baseline: 12000,
		Snapshot: snapshotFor("2026-12-05", records, calibers),
		Calibers: calibers, Evidence: mockdata.InitialEvidence(), Records: records,
	})
	biz := expByCause(exps, domain.CauseBusiness)
	if biz.Status != domain.StatusSupported || biz.Confidence != 0.88 || biz.Impact != 4000 {
		t.Fatalf("12-05 business = %+v", biz)
	}
	if biz.RequiredSource != "marketing_calendar" || biz.EvidenceIDs[0] != "EV-CAMP-1205" {
		t.Fatalf("12-05 business source/evidence = %s/%v", biz.RequiredSource, biz.EvidenceIDs)
	}
	if PrimaryCause(exps) != domain.CauseBusiness {
		t.Fatalf("primary = %s, want business_fluctuation", PrimaryCause(exps))
	}
}

func TestDeviationAndThreshold(t *testing.T) {
	if got := Deviation(16000, 12000); got != 0.3333333333333333 {
		t.Fatalf("deviation = %v", got)
	}
	if !IsAnomaly(-0.26666666666666666) || IsAnomaly(0) || IsAnomaly(0.19) {
		t.Fatal("anomaly threshold wrong")
	}
}
