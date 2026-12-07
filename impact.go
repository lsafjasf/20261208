package decisionchain

import "sort"

type DecisionRef struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type ActionDisposition struct {
	ActionID        string   `json:"actionId"`
	Title           string   `json:"title"`
	Owner           string   `json:"owner"`
	CurrentStatus   string   `json:"currentStatus"`
	EffectiveStatus string   `json:"effectiveStatus"`
	Disposition     string   `json:"disposition"`
	ViaDecisionIDs  []string `json:"viaDecisionIds"`
	Reason          string   `json:"reason"`
}

type RevocationImpact struct {
	RevocationID            string              `json:"revocationId"`
	RootDecisionID          string              `json:"rootDecisionId"`
	ReplacedBy              string              `json:"replacedBy,omitempty"`
	AffectedDecisionIDs     []string            `json:"affectedDecisionIds"`
	BasisLostDecisionIDs    []string            `json:"basisLostDecisionIds"`
	StoppedActionIDs        []string            `json:"stoppedActionIds"`
	ReviewActionIDs         []string            `json:"reviewActionIds"`
	StaleCompletedActionIDs []string            `json:"staleCompletedActionIds"`
	ActionDispositions      []ActionDisposition `json:"actionDispositions"`
	OriginalChainPreserved  bool                `json:"originalChainPreserved"`
}

func DecisionRefFrom(decision *Decision) DecisionRef {
	return DecisionRef{ID: decision.ID, Title: decision.Title, Status: decision.Status}
}

func decisionDependencyGraph(idx *Index) (dependencies map[string][]string, dependents map[string][]string) {
	dependencies = map[string][]string{}
	dependents = map[string][]string{}
	for _, link := range idx.Dataset.Links {
		if link.Kind != "decision_depends_decision" {
			continue
		}
		dependencies[link.FromID] = append(dependencies[link.FromID], link.ToID)
		dependents[link.ToID] = append(dependents[link.ToID], link.FromID)
	}
	for id := range dependencies {
		dependencies[id] = UniqueStrings(dependencies[id])
	}
	for id := range dependents {
		dependents[id] = UniqueStrings(dependents[id])
	}
	return dependencies, dependents
}

// AnalyzeRevocation propagates a revocation through decision dependencies and
// action implementation edges. It is read-only: revocation and old links stay.
func AnalyzeRevocation(idx *Index, revocation Revocation) RevocationImpact {
	_, dependents := decisionDependencyGraph(idx)
	rootID := revocation.DecisionID
	basisLost := TransitiveDependents(dependents, rootID)
	affectedSet := map[string]struct{}{rootID: {}}
	for _, id := range basisLost {
		affectedSet[id] = struct{}{}
	}
	affected := make([]string, 0, len(affectedSet))
	for id := range affectedSet {
		affected = append(affected, id)
	}
	sort.Strings(affected)

	impact := RevocationImpact{
		RevocationID:           revocation.ID,
		RootDecisionID:         rootID,
		ReplacedBy:             revocation.ReplacedBy,
		AffectedDecisionIDs:    affected,
		BasisLostDecisionIDs:   basisLost,
		ActionDispositions:     []ActionDisposition{},
		OriginalChainPreserved: true,
	}

	for _, action := range idx.Dataset.Actions {
		via := actionImplementationDecisions(idx, action.ID)
		intersectsAffected := false
		directRoot := false
		downstreamBasis := false
		for _, decisionID := range via {
			if _, ok := affectedSet[decisionID]; !ok {
				continue
			}
			intersectsAffected = true
			if decisionID == rootID {
				directRoot = true
			}
			if containsString(basisLost, decisionID) {
				downstreamBasis = true
			}
		}
		if !intersectsAffected {
			continue
		}
		disposition := ActionDisposition{
			ActionID:       action.ID,
			Title:          action.Title,
			Owner:          action.Owner,
			CurrentStatus:  action.Status,
			ViaDecisionIDs: via,
		}
		switch {
		case action.Status == "done":
			disposition.EffectiveStatus = "done"
			disposition.Disposition = "stale_completed"
			disposition.Reason = "已完成记录保留；授权链上的决定已撤销或依据失效，标记为陈旧完成而非删除"
			impact.StaleCompletedActionIDs = append(impact.StaleCompletedActionIDs, action.ID)
		case directRoot:
			disposition.EffectiveStatus = "stopped"
			disposition.Disposition = "stop"
			disposition.Reason = "行动直接实施被撤销决定，沿依赖链停止执行并保留历史"
			impact.StoppedActionIDs = append(impact.StoppedActionIDs, action.ID)
		case downstreamBasis:
			disposition.EffectiveStatus = "review_required"
			disposition.Disposition = "review"
			disposition.Reason = "行动授权决定因上游撤销而失去依据，转人工复核后再决定停止、改基或继续"
			impact.ReviewActionIDs = append(impact.ReviewActionIDs, action.ID)
		default:
			disposition.EffectiveStatus = "review_required"
			disposition.Disposition = "review"
			disposition.Reason = "行动位于撤销影响链上，需要人工复核"
			impact.ReviewActionIDs = append(impact.ReviewActionIDs, action.ID)
		}
		impact.ActionDispositions = append(impact.ActionDispositions, disposition)
	}
	sort.Strings(impact.StoppedActionIDs)
	sort.Strings(impact.ReviewActionIDs)
	sort.Strings(impact.StaleCompletedActionIDs)
	sort.SliceStable(impact.ActionDispositions, func(i, j int) bool {
		return impact.ActionDispositions[i].ActionID < impact.ActionDispositions[j].ActionID
	})
	return impact
}

func TransitiveDependents(dependents map[string][]string, root string) []string {
	seen := map[string]struct{}{}
	queue := append([]string{}, dependents[root]...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		queue = append(queue, dependents[id]...)
	}
	return UniqueStrings(mapsKeys(seen))
}

func mapsKeys(set map[string]struct{}) []string {
	result := make([]string, 0, len(set))
	for key := range set {
		result = append(result, key)
	}
	return result
}

func actionImplementationDecisions(idx *Index, actionID string) []string {
	links := idx.LinksFrom("action", actionID, "action_implements_decision")
	result := make([]string, 0, len(links))
	for _, link := range links {
		if link.ToType == "decision" {
			result = append(result, link.ToID)
		}
	}
	return UniqueStrings(result)
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
