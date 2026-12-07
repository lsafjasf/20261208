// Package transcribe contains a local mock transcription engine.
//
// There is no real audio processing: each segment is represented by spoken
// token sequences. The mock deliberately contains oral repetitions
// (consecutive duplicated tokens) and unclear tokens, which drive the
// reported confidence down, mirroring a low-quality ASR result.
package transcribe

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"evidencechain/internal/domain"
)

// UnclearToken stands in for audio the mock engine cannot recognize.
const UnclearToken = "<听不清>"

const (
	baseConfidence = 0.99
	repeatPenalty  = 0.08
	unclearPenalty = 0.15
	minConfidence  = 0.20
	unclearMarkup  = "[?]"
)

// AudioSegment is one spoken segment. Takes maps a model version to the token
// sequence "heard" by that version, allowing re-transcription to produce a
// genuinely different text rather than a fabricated diff.
type AudioSegment struct {
	ID     string
	Span   domain.Span
	Anchor domain.ChainAnchor
	Takes  map[string][]string
}

// Engine is the local mock transcriber.
type Engine struct {
	Version string
	Now     func() time.Time
}

// ModelVersion reports the configured ASR model version.
func (e *Engine) ModelVersion() string { return e.Version }

// Transcribe runs the mock ASR for the configured model version.
func (e *Engine) Transcribe(ctx context.Context, seg AudioSegment) (domain.MachineTranscript, error) {
	if err := ctx.Err(); err != nil {
		return domain.MachineTranscript{}, err
	}
	now := e.Now
	if now == nil {
		now = time.Now
	}
	tokens, ok := seg.Takes[e.Version]
	if !ok {
		return domain.MachineTranscript{}, fmt.Errorf("segment %s: no take for model version %q", seg.ID, e.Version)
	}
	if len(tokens) == 0 {
		return domain.MachineTranscript{}, fmt.Errorf("segment %s: empty take", seg.ID)
	}

	raw := strings.Join(tokens, "")

	repeats := 0
	cleaned := make([]string, 0, len(tokens))
	unclear := 0
	for _, tok := range tokens {
		if tok == UnclearToken {
			unclear++
			cleaned = append(cleaned, unclearMarkup)
			continue
		}
		if len(cleaned) > 0 && cleaned[len(cleaned)-1] == tok {
			repeats++
			continue // oral repetition: keep the first occurrence only
		}
		cleaned = append(cleaned, tok)
	}

	confidence := baseConfidence - float64(repeats)*repeatPenalty - float64(unclear)*unclearPenalty
	confidence = max(minConfidence, min(1.0, confidence))

	return domain.MachineTranscript{
		Text:          strings.Join(slices.Compact(cleaned), ""),
		RawText:       raw,
		Confidence:    round2(confidence),
		ModelVersion:  e.Version,
		ComputedAt:    now(),
		RepeatEvents:  repeats,
		UnclearTokens: unclear,
	}, nil
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
