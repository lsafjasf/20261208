package analyze

import "difcheck/internal/model"

type aggregator struct {
	group       model.Group
	optionOrder []string
	answer      string
	n           int
	correct     int
	optionCount map[string]int
}

func newAggregator(g model.Group, optionOrder []string, answer string) *aggregator {
	a := &aggregator{
		group:       g,
		optionOrder: optionOrder,
		answer:      answer,
		optionCount: map[string]int{},
	}
	for _, opt := range optionOrder {
		a.optionCount[opt] = 0
	}
	return a
}

func (a *aggregator) add(resp model.Response) {
	a.n++
	if resp.Correct {
		a.correct++
	}
	a.optionCount[resp.Selected]++
}

func (a *aggregator) rate() float64 {
	if a.n == 0 {
		return 0
	}
	return float64(a.correct) / float64(a.n)
}

func (a *aggregator) result(minSample int) GroupResult {
	gr := GroupResult{
		GroupID:        a.group.ID,
		Label:          a.group.Label,
		Language:       a.group.Language,
		Curriculum:     a.group.Curriculum,
		N:              a.n,
		Correct:        a.correct,
		CorrectRate:    a.rate(),
		MeetsThreshold: a.n >= minSample,
	}
	for _, opt := range a.optionOrder {
		count := a.optionCount[opt]
		share := 0.0
		if a.n > 0 {
			share = float64(count) / float64(a.n)
		}
		gr.Distribution = append(gr.Distribution, Distribution{
			Option: opt, Count: count, Share: share, Correct: opt == a.answer,
		})
	}
	return gr
}
