package series

import (
	"testing"
	"time"
)

func floatPtr(v float64) *float64 { return &v }

func TestDetectBlocksFindsContiguousRuns(t *testing.T) {
	now := time.Now()
	samples := []Sample{
		{Timestamp: now, Value: floatPtr(1)},
		{Timestamp: now, Value: nil},
		{Timestamp: now, Value: nil},
		{Timestamp: now, Value: floatPtr(2)},
		{Timestamp: now, Value: nil},
	}
	report := DetectBlocks("m", samples, now)
	if report.BlockCount != 2 || report.MissingCount != 3 || report.ObservedCount != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.Blocks[0].ID != "B1" || report.Blocks[0].Length != 2 ||
		len(report.Blocks[0].Positions) != 2 || report.Blocks[0].Positions[1] != 2 {
		t.Fatalf("bad first block: %+v", report.Blocks[0])
	}
	if report.Blocks[1].Positions[0] != 4 {
		t.Fatalf("bad second block: %+v", report.Blocks[1])
	}
}

func TestBuildPointsKeepsProvenance(t *testing.T) {
	now := time.Now()
	points := BuildPoints([]Sample{
		{Timestamp: now, Value: floatPtr(7)},
		{Timestamp: now, Value: nil},
	})
	if !points[0].IsObserved() || points[0].Value != 7 {
		t.Fatalf("observed point wrong: %+v", points[0])
	}
	if points[1].Provenance != ProvenanceEstimated || points[1].EstimateID != "" {
		t.Fatalf("estimated point wrong: %+v", points[1])
	}
}

func TestMockSamplesHasTwoBlocks(t *testing.T) {
	report := DetectBlocks(MockMetricID, MockSamples(), time.Now())
	if report.BlockCount != 2 {
		t.Fatalf("mock feed should contain two missing blocks, got %d", report.BlockCount)
	}
	for _, b := range report.Blocks {
		if b.Length != 2 {
			t.Fatalf("mock block %s should have length 2, got %d", b.ID, b.Length)
		}
	}
}
