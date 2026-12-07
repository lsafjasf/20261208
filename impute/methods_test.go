package impute

import (
	"math"
	"testing"
	"time"

	"blockimpute/series"
)

func mockSamples() []series.Sample {
	samples := series.MockSamples()
	return samples
}

func floatPtr(v float64) *float64 { return &v }

func firstBlock(t *testing.T, samples []series.Sample) series.Block {
	t.Helper()
	report := series.DetectBlocks(series.MockMetricID, samples, time.Now())
	return report.Blocks[0]
}

func TestBlockMeanTagsMethodAndVersion(t *testing.T) {
	at := time.Now()
	samples := mockSamples()
	rows, err := BlockMean{}.Estimate(series.MockMetricID, samples, firstBlock(t, samples), at)
	if err != nil {
		t.Fatal(err)
	}
	// Observed mean of the mock feed.
	wantMean := (10.0 + 12 + 14 + 20 + 22 + 28 + 30 + 32) / 8
	for _, row := range rows {
		if row.Method != "block_mean" || row.MethodVer != "v1" {
			t.Fatalf("estimate must keep method identity, got %s %s", row.Method, row.MethodVer)
		}
		if math.Abs(row.Candidate-wantMean) > 1e-9 {
			t.Fatalf("mean candidate = %v, want %v", row.Candidate, wantMean)
		}
		if row.Original != nil || row.Status != StatusCandidate {
			t.Fatalf("new estimate must be a candidate with no original: %+v", row)
		}
		if row.ID != "EST-v1-B1-p03" && row.ID != "EST-v1-B1-p04" {
			t.Fatalf("unexpected estimate id %s", row.ID)
		}
	}
}

func TestLinearInterpolationBracketsBlock(t *testing.T) {
	at := time.Now()
	samples := mockSamples()
	block := firstBlock(t, samples)
	rows, err := LinearInterpolation{}.Estimate(series.MockMetricID, samples, block, at)
	if err != nil {
		t.Fatal(err)
	}
	// B1 sits between observed 14 (index 2) and 20 (index 5).
	want := []float64{16, 18}
	if len(rows) != 2 {
		t.Fatalf("expected 2 estimates, got %d", len(rows))
	}
	for i, row := range rows {
		if row.Method != "linear_interpolation" || row.MethodVer != "v2" {
			t.Fatalf("method tags missing: %+v", row)
		}
		if math.Abs(row.Candidate-want[i]) > 1e-9 {
			t.Fatalf("position %d candidate = %v, want %v", row.Position, row.Candidate, want[i])
		}
	}
}

func TestEdgeBlockFallsBackToMean(t *testing.T) {
	at := time.Now()
	samples := []series.Sample{
		{Timestamp: time.Now(), Value: nil},
		{Timestamp: time.Now(), Value: nil},
		{Timestamp: time.Now(), Value: floatPtr(4)},
		{Timestamp: time.Now(), Value: floatPtr(8)},
	}
	report := series.DetectBlocks("m", samples, at)
	rows, err := LinearInterpolation{}.Estimate("m", samples, report.Blocks[0], at)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if math.Abs(row.Candidate-6.0) > 1e-9 {
			t.Fatalf("edge fallback should use observed mean 6, got %v", row.Candidate)
		}
	}
}

func TestNoObservedValuesErrors(t *testing.T) {
	at := time.Now()
	samples := []series.Sample{{Timestamp: time.Now(), Value: nil}}
	block := series.Block{ID: "B1", Positions: []int{0}, Length: 1}
	_, err := BlockMean{}.Estimate("m", samples, block, at)
	if err == nil {
		t.Fatal("expected error when no observed values exist")
	}
}
