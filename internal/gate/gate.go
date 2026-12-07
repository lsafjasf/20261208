// Package gate implements the human-fixation gate: a cause may only be
// fixed when at least one cited evidence hits BOTH the case window and the
// cause-required source. Failed attempts produce structured gaps and return
// the case to pending review.
package gate

import (
	"fmt"
	"strings"
	"time"

	"attribution/internal/domain"
)

// Input is one confirmation request.
type Input struct {
	Case          *domain.Case
	Run           *domain.Run
	Cause         string
	CitedEvidence []string
	Reviewer      string
	Note          string
	SubmittedAt   time.Time
	PreviousID    string // latest prior confirmation id for the same case
	Seq           int    // new confirmation sequence
	AllEvidence   []domain.Evidence
}

// Result is the fully built confirmation plus the per-evidence gap details.
type Result struct {
	Confirmation domain.Confirmation
	GapDetails   []string
	MissingDims  []string
}

// Evaluate runs the gate and builds the confirmation record (not persisted).
func Evaluate(in Input) Result {
	ex := findExplanation(in.Run, in.Cause)
	requiredWindow := in.Case.WindowID
	requiredSource := ""
	exSeq := 0
	exTitle := domain.CauseTitles[in.Cause]
	if ex != nil {
		requiredWindow = ex.RequiredWindow
		requiredSource = ex.RequiredSource
		exSeq = ex.Seq
		exTitle = ex.Title
	}

	byID := map[string]domain.Evidence{}
	for _, e := range in.AllEvidence {
		byID[e.EvidenceID] = e
	}

	conf := domain.Confirmation{
		ConfirmationID:        fmt.Sprintf("CONF-%04d", in.Seq),
		Seq:                   in.Seq,
		Reconfirms:            in.PreviousID,
		CaseID:                in.Case.CaseID,
		Reviewer:              in.Reviewer,
		Note:                  in.Note,
		SubmittedAt:           in.SubmittedAt,
		RequestedCause:        in.Cause,
		ExplanationSeq:        exSeq,
		ExplanationTitle:      exTitle,
		RequiredWindow:        requiredWindow,
		RequiredSource:        requiredSource,
		GateChecks:            []domain.GateCheck{},
		QualifyingEvidenceIDs: []string{},
		EvidenceChain:         []domain.Evidence{},
		Gaps:                  []string{},
	}

	gapDetails := []string{}
	missingWindow, missingSource := false, false

	for _, evID := range in.CitedEvidence {
		check := domain.GateCheck{EvidenceID: evID}
		ev, found := byID[evID]
		check.Found = found
		if !found {
			check.Reason = fmt.Sprintf("证据 %s 不存在于证据登记", evID)
			check.BothHit = false
			conf.GateChecks = append(conf.GateChecks, check)
			gapDetails = append(gapDetails, fmt.Sprintf("证据 %s 不存在", evID))
			missingWindow, missingSource = true, true
			continue
		}

		check.EvidenceWindow = ev.WindowID
		check.EvidenceSource = ev.Source
		check.WindowHit = ev.WindowID == requiredWindow
		check.SourceHit = ev.Source == requiredSource
		check.BothHit = check.WindowHit && check.SourceHit
		conf.EvidenceChain = append(conf.EvidenceChain, ev)

		switch {
		case check.BothHit:
			check.Reason = "同时命中对应时间窗与来源，闸门通过"
			conf.QualifyingEvidenceIDs = append(conf.QualifyingEvidenceIDs, evID)
		case check.SourceHit && !check.WindowHit:
			check.Reason = fmt.Sprintf("时间窗不匹配：证据属于窗口 %s，案例对应窗口 %s", ev.WindowID, requiredWindow)
			gapDetails = append(gapDetails, fmt.Sprintf("证据 %s 未命中对应时间窗 %s（实际窗口 %s）", evID, requiredWindow, ev.WindowID))
			missingWindow = true
		case check.WindowHit && !check.SourceHit:
			check.Reason = fmt.Sprintf("来源不匹配：证据来源 %s，固定 %s 要求来源 %s", ev.Source, in.Cause, requiredSource)
			gapDetails = append(gapDetails, fmt.Sprintf("证据 %s 未命中对应来源 %s（实际来源 %s）", evID, requiredSource, ev.Source))
			missingSource = true
		default:
			check.Reason = fmt.Sprintf("时间窗与来源均不匹配：证据属于窗口 %s（要求 %s），来源 %s（要求 %s）",
				ev.WindowID, requiredWindow, ev.Source, requiredSource)
			gapDetails = append(gapDetails, fmt.Sprintf("证据 %s 未同时命中时间窗 %s 与来源 %s（实际窗口 %s，来源 %s）",
				evID, requiredWindow, requiredSource, ev.WindowID, ev.Source))
			missingWindow, missingSource = true, true
		}
		conf.GateChecks = append(conf.GateChecks, check)
	}

	conf.Accepted = len(conf.QualifyingEvidenceIDs) > 0
	conf.Gaps = gapDetails
	if conf.Accepted {
		conf.CaseStatusAfter = domain.CaseConfirmed
	} else {
		conf.CaseStatusAfter = domain.CasePending
	}

	missingDims := []string{}
	if missingWindow {
		missingDims = append(missingDims, "window")
	}
	if missingSource {
		missingDims = append(missingDims, "source")
	}
	return Result{Confirmation: conf, GapDetails: gapDetails, MissingDims: missingDims}
}

func findExplanation(run *domain.Run, cause string) *domain.Explanation {
	if run == nil {
		return nil
	}
	for i := range run.Explanations {
		if run.Explanations[i].Cause == cause {
			return &run.Explanations[i]
		}
	}
	return nil
}

// JoinGaps joins per-evidence gap details into the case gap detail string.
func JoinGaps(details []string) string { return strings.Join(details, "；") }

// FormatEvidenceIDs renders an id list as [A, B] for history notes.
func FormatEvidenceIDs(ids []string) string { return "[" + strings.Join(ids, ",") + "]" }
