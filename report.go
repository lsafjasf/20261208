package decisionchain

import (
	"sort"
	"time"
)

type Report struct {
	Schema          string    `json:"schema"`
	GeneratedAt     string    `json:"generatedAt"`
	Counts          Counts    `json:"counts"`
	IntegrityIssues []Issue   `json:"integrityIssues"`
	Overlaps        []Overlap `json:"overlaps"`
	Chains          []Chain   `json:"chains"`
}

type Chain struct {
	Decision           Decision          `json:"decision"`
	MeetingTitle       string            `json:"meetingTitle"`
	SourceUtterances   []Utterance       `json:"sourceUtterances"`
	Evidence           []Evidence        `json:"evidence"`
	DependsOn          []DecisionRef     `json:"dependsOn"`
	Replaces           []DecisionRef     `json:"replaces"`
	ReplacedBy         []DecisionRef     `json:"replacedBy"`
	DependentDecisions []DecisionRef     `json:"dependentDecisions"`
	Actions            []ChainAction     `json:"actions"`
	Revocation         *Revocation       `json:"revocation,omitempty"`
	Propagation        *RevocationImpact `json:"propagation,omitempty"`
}

type ChainAction struct {
	Action              Action   `json:"action"`
	ViaDecisionIDs      []string `json:"viaDecisionIds"`
	DeadlineEvidenceIDs []string `json:"deadlineEvidenceIds"`
}

func BuildReport(ds *Dataset, now time.Time) Report {
	validation := Validate(ds, now)
	idx := BuildIndex(ds)
	report := Report{
		Schema:      schemaVersion,
		GeneratedAt: formatTimestamp(now),
		Counts:      validation.Counts,
		Overlaps:    validation.Overlaps,
		Chains:      []Chain{},
	}
	if len(validation.Issues) > 0 {
		report.IntegrityIssues = validation.Issues
	}

	decisions := append([]Decision{}, ds.Decisions...)
	sort.SliceStable(decisions, func(i, j int) bool { return decisions[i].ID < decisions[j].ID })
	for _, decision := range decisions {
		chain := buildChain(idx, decision)
		report.Chains = append(report.Chains, chain)
	}
	return report
}

func buildChain(idx *Index, decision Decision) Chain {
	chain := Chain{
		Decision:           decision,
		SourceUtterances:   []Utterance{},
		Evidence:           []Evidence{},
		DependsOn:          []DecisionRef{},
		Replaces:           []DecisionRef{},
		ReplacedBy:         []DecisionRef{},
		DependentDecisions: []DecisionRef{},
		Actions:            []ChainAction{},
	}
	if meeting := idx.Meetings[decision.MeetingID]; meeting != nil {
		chain.MeetingTitle = meeting.Title
	}

	for _, link := range idx.LinksFrom("decision", decision.ID, "decision_from_utterance") {
		if utterance := idx.Utterances[link.ToID]; utterance != nil {
			chain.SourceUtterances = append(chain.SourceUtterances, *utterance)
		}
	}
	sort.SliceStable(chain.SourceUtterances, func(i, j int) bool {
		if chain.SourceUtterances[i].Order != chain.SourceUtterances[j].Order {
			return chain.SourceUtterances[i].Order < chain.SourceUtterances[j].Order
		}
		return chain.SourceUtterances[i].ID < chain.SourceUtterances[j].ID
	})

	for _, link := range idx.LinksFrom("decision", decision.ID, "decision_supported_by_evidence") {
		if evidence := idx.Evidence[link.ToID]; evidence != nil {
			chain.Evidence = append(chain.Evidence, *evidence)
		}
	}
	sort.SliceStable(chain.Evidence, func(i, j int) bool { return chain.Evidence[i].ID < chain.Evidence[j].ID })

	for _, link := range idx.LinksFrom("decision", decision.ID, "decision_depends_decision") {
		if related := idx.Decisions[link.ToID]; related != nil {
			chain.DependsOn = append(chain.DependsOn, DecisionRefFrom(related))
		}
	}
	for _, link := range idx.LinksFrom("decision", decision.ID, "decision_replaces_decision") {
		if related := idx.Decisions[link.ToID]; related != nil {
			chain.Replaces = append(chain.Replaces, DecisionRefFrom(related))
		}
	}
	for _, link := range idx.LinksTo("decision", decision.ID, "decision_replaces_decision") {
		if related := idx.Decisions[link.FromID]; related != nil {
			chain.ReplacedBy = append(chain.ReplacedBy, DecisionRefFrom(related))
		}
	}
	for _, link := range idx.LinksTo("decision", decision.ID, "decision_depends_decision") {
		if related := idx.Decisions[link.FromID]; related != nil {
			chain.DependentDecisions = append(chain.DependentDecisions, DecisionRefFrom(related))
		}
	}
	sortDecisionRefs(chain.DependsOn)
	sortDecisionRefs(chain.Replaces)
	sortDecisionRefs(chain.ReplacedBy)
	sortDecisionRefs(chain.DependentDecisions)

	actionIDs := map[string]struct{}{}
	for _, link := range idx.LinksTo("decision", decision.ID, "action_implements_decision") {
		if link.FromType == "action" {
			actionIDs[link.FromID] = struct{}{}
		}
	}
	orderedActionIDs := make([]string, 0, len(actionIDs))
	for actionID := range actionIDs {
		orderedActionIDs = append(orderedActionIDs, actionID)
	}
	sort.Strings(orderedActionIDs)
	for _, actionID := range orderedActionIDs {
		action := idx.Actions[actionID]
		if action == nil {
			continue
		}
		deadlineEvidenceIDs := []string{}
		for _, link := range idx.LinksFrom("action", actionID, "action_deadline_basis_evidence") {
			if link.ToType == "evidence" {
				deadlineEvidenceIDs = append(deadlineEvidenceIDs, link.ToID)
			}
		}
		chain.Actions = append(chain.Actions, ChainAction{
			Action:              *action,
			ViaDecisionIDs:      actionImplementationDecisions(idx, actionID),
			DeadlineEvidenceIDs: UniqueStrings(deadlineEvidenceIDs),
		})
	}

	if decision.RevocationID != "" {
		if revocation := idx.Revocations[decision.RevocationID]; revocation != nil {
			chain.Revocation = revocation
			propagation := AnalyzeRevocation(idx, *revocation)
			chain.Propagation = &propagation
		}
	}
	return chain
}

func sortDecisionRefs(refs []DecisionRef) {
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].ID < refs[j].ID })
}
