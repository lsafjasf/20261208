package aggregate

import (
	"testing"

	"attribution/internal/domain"
	"attribution/internal/mockdata"
)

func fixtureRecords() []domain.Record {
	initial := mockdata.InitialBatch().Records
	late := mockdata.LateBatch().Records
	return append(initial, late...)
}

func TestActiveCaliberByEventWindow(t *testing.T) {
	calibers := mockdata.Calibers()
	cases := map[string]string{
		"2026-12-03": "CAL-V1-CREATED",
		"2026-12-05": "CAL-V1-CREATED",
		"2026-12-06": "CAL-V1-CREATED",
		"2026-12-07": "CAL-V2-PAID",
	}
	for window, want := range cases {
		got := ActiveCaliber(calibers, window, "gmv").ID
		if got != want {
			t.Errorf("ActiveCaliber(%s) = %s, want %s", window, got, want)
		}
	}
	prev, ok := PreviousCaliber(calibers, "CAL-V2-PAID", "gmv")
	if !ok || prev.ID != "CAL-V1-CREATED" {
		t.Fatalf("PreviousCaliber(V2) = %+v ok=%v", prev, ok)
	}
}

func TestWindowValuesAndCaliberBridge(t *testing.T) {
	records := mockdata.InitialBatch().Records
	calibers := mockdata.Calibers()
	v1 := ActiveCaliber(calibers, "2026-12-06", "gmv")
	v2 := ActiveCaliber(calibers, "2026-12-07", "gmv")

	dec06 := Build("2026-12-06", "gmv", v1, records)
	if dec06.Value != 7200 || dec06.RecordCount != 6 {
		t.Fatalf("initial 12-06 = %v/%d, want 7200/6", dec06.Value, dec06.RecordCount)
	}
	if dec06.LateRecordCount != 0 || dec06.LateValue != 0 {
		t.Fatalf("initial 12-06 late counters = %d/%v, want 0/0", dec06.LateRecordCount, dec06.LateValue)
	}

	dec07v2 := Build("2026-12-07", "gmv", v2, records)
	if dec07v2.Value != 8800 || dec07v2.RecordCount != 5 {
		t.Fatalf("12-07 under V2 = %v/%d, want 8800/5", dec07v2.Value, dec07v2.RecordCount)
	}
	prev, _ := PreviousCaliber(calibers, v2.ID, "gmv")
	dec07v1 := Build("2026-12-07", "gmv", prev, records)
	if dec07v1.Value != 11200 || dec07v1.RecordCount != 7 {
		t.Fatalf("12-07 under V1 = %v/%d, want 11200/7", dec07v1.Value, dec07v1.RecordCount)
	}
	if delta := dec07v2.Value - dec07v1.Value; delta != -2400 {
		t.Fatalf("caliber bridge delta = %v, want -2400", delta)
	}
}

func TestBackfillSnapshotIncludesLateRecordsByEventTime(t *testing.T) {
	records := fixtureRecords()
	v1 := mockdata.Calibers()[0]
	agg := Build("2026-12-06", "gmv", v1, records)
	if agg.Value != 12000 || agg.RecordCount != 10 {
		t.Fatalf("backfilled 12-06 = %v/%d, want 12000/10", agg.Value, agg.RecordCount)
	}
	if agg.LateRecordCount != 4 || agg.LateValue != 4800 {
		t.Fatalf("late counters = %d/%v, want 4/4800", agg.LateRecordCount, agg.LateValue)
	}
	wantIDs := map[string]bool{
		"R-20261206-07": true, "R-20261206-08": true,
		"R-20261206-09": true, "R-20261206-10": true,
	}
	got := map[string]bool{}
	for _, id := range agg.RecordIDs {
		got[id] = true
	}
	for id := range wantIDs {
		if !got[id] {
			t.Errorf("late record %s missing from snapshot ids", id)
		}
	}
}
