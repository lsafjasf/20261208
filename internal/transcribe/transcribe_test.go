package transcribe

import (
	"context"
	"testing"
	"time"

	"evidencechain/internal/domain"
)

func testNow() time.Time { return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) }

func TestTranscribeCollapsesRepetitionsAndPenalizes(t *testing.T) {
	eng := &Engine{Version: ModelV1ForTest, Now: testNow}
	seg := AudioSegment{
		ID:     "s1",
		Span:   domain.Span{StartMS: 0, EndMS: 1000},
		Anchor: domain.ChainAnchor{Topic: "t", Person: "p", Time: testNow()},
		Takes: map[string][]string{
			ModelV1ForTest: {"我", "我", "觉得", UnclearToken, "延期"},
		},
	}

	mt, err := eng.Transcribe(context.Background(), seg)
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if mt.RawText != "我我觉得"+UnclearToken+"延期" {
		t.Fatalf("raw text not preserved: %q", mt.RawText)
	}
	if mt.Text != "我觉得[?]延期" {
		t.Fatalf("repetitions/unclear not normalized: %q", mt.Text)
	}
	if mt.RepeatEvents != 1 || mt.UnclearTokens != 1 {
		t.Fatalf("event counts = (%d,%d), want (1,1)", mt.RepeatEvents, mt.UnclearTokens)
	}
	// 0.99 - 0.08 (one repeat) - 0.15 (one unclear) = 0.76
	if mt.Confidence != 0.76 {
		t.Fatalf("confidence = %.2f, want 0.76", mt.Confidence)
	}
	if mt.ModelVersion != ModelV1ForTest || !mt.ComputedAt.Equal(testNow()) {
		t.Fatalf("metadata mismatch: %+v", mt)
	}
}

func TestTranscribeMissingTake(t *testing.T) {
	eng := &Engine{Version: "nope", Now: testNow}
	seg := AudioSegment{ID: "s2", Takes: map[string][]string{"other": {"a"}}}
	if _, err := eng.Transcribe(context.Background(), seg); err == nil {
		t.Fatal("expected error for missing model take")
	}
}

func TestTranscribeContextCancellation(t *testing.T) {
	eng := &Engine{Version: "v", Now: testNow}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	seg := AudioSegment{ID: "s3", Takes: map[string][]string{"v": {"a"}}}
	if _, err := eng.Transcribe(ctx, seg); err == nil {
		t.Fatal("expected context error")
	}
}

func TestConfidenceFloor(t *testing.T) {
	eng := &Engine{Version: "v", Now: testNow}
	tokens := []string{}
	for range 20 {
		tokens = append(tokens, UnclearToken)
	}
	seg := AudioSegment{ID: "s4", Takes: map[string][]string{"v": tokens}}
	mt, err := eng.Transcribe(context.Background(), seg)
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if mt.Confidence < minConfidence {
		t.Fatalf("confidence %.2f below floor %.2f", mt.Confidence, minConfidence)
	}
}

// ModelV1ForTest is a local version label for engine tests.
const ModelV1ForTest = "test-v1"
