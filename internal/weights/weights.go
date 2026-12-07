package weights

import (
	"errors"
	"fmt"

	"summaryrank/internal/model"
)

// Normalize 把整数原始权重归一化到和为 1。
func Normalize(raw model.RawWeights) model.Weights {
	sum := float64(raw.Change + raw.Sample + raw.Evidence)
	if sum == 0 {
		return model.Weights{}
	}
	return model.Weights{
		Change:   float64(raw.Change) / sum,
		Sample:   float64(raw.Sample) / sum,
		Evidence: float64(raw.Evidence) / sum,
	}
}

func applyFactor(raw model.RawWeights, factor string, delta int) (model.RawWeights, error) {
	switch factor {
	case "change":
		raw.Change += delta
	case "sample":
		raw.Sample += delta
	case "evidence":
		raw.Evidence += delta
	default:
		return raw, fmt.Errorf("unknown weight factor %q", factor)
	}
	if raw.Change < 0 || raw.Sample < 0 || raw.Evidence < 0 {
		return raw, errors.New("weight factor must stay non-negative")
	}
	return raw, nil
}

func rawEqual(a, b model.RawWeights) bool {
	return a.Change == b.Change && a.Sample == b.Sample && a.Evidence == b.Evidence
}

// Replay 回放分步调整链，校验落盘的每一步 before/after 与最终权重自洽。
// 每次调整只允许改动一个因子。
func Replay(p model.WeightProfile) error {
	cur := p.InitialRawWeights
	for _, step := range p.Steps {
		if !rawEqual(cur, step.RawBefore) {
			return fmt.Errorf("weight step %d: rawBefore mismatch, want %+v got %+v",
				step.Seq, cur, step.RawBefore)
		}
		next, err := applyFactor(cur, step.Factor, step.Delta)
		if err != nil {
			return fmt.Errorf("weight step %d: %w", step.Seq, err)
		}
		if !rawEqual(next, step.RawAfter) {
			return fmt.Errorf("weight step %d: rawAfter mismatch, want %+v got %+v",
				step.Seq, next, step.RawAfter)
		}
		cur = next
	}
	if !rawEqual(cur, p.RawWeights) {
		return fmt.Errorf("final raw weights mismatch, replayed %+v but stored %+v", cur, p.RawWeights)
	}
	want := Normalize(p.RawWeights)
	got := p.Weights
	const eps = 1e-12
	if abs(want.Change-got.Change) > eps || abs(want.Sample-got.Sample) > eps ||
		abs(want.Evidence-got.Evidence) > eps {
		return fmt.Errorf("normalized weights mismatch, replayed %+v but stored %+v", want, got)
	}
	return nil
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
