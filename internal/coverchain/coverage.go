package coverchain

import (
	"fmt"
	"math"
	"sort"
)

// buildRootPaths 计算每个需求根的可达闭包与全部根到叶路径。
func (e *engine) buildRootPaths() {
	adj := e.traversalAdj()
	for _, rootID := range e.rootIDs {
		closure := map[string]bool{rootID: true}
		queue := []string{rootID}
		for len(queue) > 0 {
			node := queue[0]
			queue = queue[1:]
			for _, edge := range adj[node] {
				if !closure[edge.To] {
					closure[edge.To] = true
					queue = append(queue, edge.To)
				}
			}
		}
		e.closures[rootID] = closure

		paths := make([]PathReport, 0)
		nodePath := []string{rootID}
		edgePath := make([]*Link, 0)
		var dfs func(node string)
		dfs = func(node string) {
			outgoing := adj[node]
			if len(outgoing) == 0 {
				paths = append(paths, e.makePathReport(rootID, len(paths)+1,
					append([]string{}, nodePath...), append([]*Link{}, edgePath...)))
				return
			}
			for _, edge := range outgoing {
				if indexOfString(nodePath, edge.To) >= 0 {
					continue
				}
				nodePath = append(nodePath, edge.To)
				edgePath = append(edgePath, edge)
				dfs(edge.To)
				edgePath = edgePath[:len(edgePath)-1]
				nodePath = nodePath[:len(nodePath)-1]
			}
		}
		dfs(rootID)
		e.pathsByRoot[rootID] = paths

		item := e.items[rootID]
		e.rootReports = append(e.rootReports, RootReport{
			RootID:       rootID,
			Title:        item.Title,
			Status:       item.Status,
			Approximate:  item.Status == "approximate",
			Paths:        paths,
			ExemptionIDs: []string{},
		})
	}
}

func (e *engine) makePathReport(rootID string, seq int, nodeIDs []string, edges []*Link) PathReport {
	linkIDs := make([]string, 0, len(edges))
	nodeSet := make(map[string]bool, len(nodeIDs))
	for _, id := range nodeIDs {
		nodeSet[id] = true
	}
	for _, edge := range edges {
		linkIDs = append(linkIDs, edge.ID)
	}

	brokenAttachments := make([]string, 0)
	for _, broken := range e.brokenLinks {
		if nodeSet[broken.From] {
			brokenAttachments = append(brokenAttachments, broken.ID)
		}
	}

	openNodes := make([]string, 0)
	for _, id := range nodeIDs {
		item := e.items[id]
		if stageRank[item.Stage] >= stageRank[StageDesign] && !DoneStatuses[item.Status] {
			openNodes = append(openNodes, id)
		}
	}

	terminal := e.items[nodeIDs[len(nodeIDs)-1]]
	verified := terminal.Stage == StageTest &&
		len(brokenAttachments) == 0 && len(openNodes) == 0

	report := PathReport{
		PathID:   fmt.Sprintf("PATH-%s-%02d", rootID, seq),
		NodeIDs:  nodeIDs,
		LinkIDs:  linkIDs,
		Verified: verified,
	}
	if len(brokenAttachments) > 0 {
		report.BrokenLinkIDs = brokenAttachments
	}
	if len(openNodes) > 0 {
		report.OpenNodeIDs = openNodes
	}
	return report
}

// buildWithdrawalChains 为每条撤回记录枚举父需求下的全部子链路，
// 父项撤回会让所有未完成链路暂停、已完成下游变为陈旧完成。
func (e *engine) buildWithdrawalChains() {
	rootIndex := make(map[string]*RootReport, len(e.rootReports))
	for i := range e.rootReports {
		rootIndex[e.rootReports[i].RootID] = &e.rootReports[i]
	}

	for _, withdrawal := range e.project.Withdrawals {
		paths := e.pathsByRoot[withdrawal.TargetID]
		chains := make([]ChainReport, 0, len(paths))
		staleFirst := make(map[string]int)
		pausedFirst := make(map[string]int)
		firstSeen := 0
		hasPausedChain := false

		for i, path := range paths {
			subRequirement := ""
			for _, id := range path.NodeIDs[1:] {
				if e.items[id].Stage == StageRequirement {
					subRequirement = id
					break
				}
			}

			nodes := make([]ChainNode, 0, len(path.NodeIDs))
			for _, id := range path.NodeIDs {
				item := e.items[id]
				effective := "paused"
				if item.Stage != StageRequirement && DoneStatuses[item.Status] {
					effective = "stale_completed"
					if _, seen := staleFirst[id]; !seen {
						staleFirst[id] = firstSeen
					}
				} else if item.Stage != StageRequirement {
					if _, seen := pausedFirst[id]; !seen {
						pausedFirst[id] = firstSeen
					}
				}
				firstSeen++
				nodes = append(nodes, ChainNode{
					ID:             id,
					Stage:          item.Stage,
					Title:          item.Title,
					RawStatus:      item.Status,
					EffectiveState: effective,
				})
			}

			var unfinished []string
			if len(path.OpenNodeIDs) > 0 {
				unfinished = append([]string{}, path.OpenNodeIDs...)
			}
			disposition := "stale_fully_completed"
			if len(unfinished) > 0 {
				disposition = "paused_unfinished"
				hasPausedChain = true
			}

			chains = append(chains, ChainReport{
				ChainID:          fmt.Sprintf("WC-%s-%02d", withdrawal.ID, i+1),
				WithdrawalID:     withdrawal.ID,
				RootID:           withdrawal.TargetID,
				SubRequirementID: subRequirement,
				Path:             append([]string{}, path.NodeIDs...),
				Nodes:            nodes,
				LinkIDs:          append([]string{}, path.LinkIDs...),
				UnfinishedIDs:    unfinished,
				Disposition:      disposition,
			})
		}

		e.chains = append(e.chains, chains...)

		rootReport := rootIndex[withdrawal.TargetID]
		if rootReport != nil {
			rootReport.WithdrawalID = withdrawal.ID
			if hasPausedChain {
				rootReport.Disposition = "paused_unfinished"
			} else {
				rootReport.Disposition = "stale_fully_completed"
			}
			if staleIDs := orderByStageAndSeen(e.items, staleFirst); len(staleIDs) > 0 {
				rootReport.StaleCompletedIDs = staleIDs
			}
			if pausedIDs := orderByStageAndSeen(e.items, pausedFirst); len(pausedIDs) > 0 {
				rootReport.PausedIDs = pausedIDs
			}
		}
	}
}

func orderByStageAndSeen(items map[string]*Item, firstSeen map[string]int) []string {
	ids := make([]string, 0, len(firstSeen))
	for id := range firstSeen {
		ids = append(ids, id)
	}
	sort.SliceStable(ids, func(i, j int) bool {
		left := stageRank[items[ids[i]].Stage]
		right := stageRank[items[ids[j]].Stage]
		if left != right {
			return left < right
		}
		return firstSeen[ids[i]] < firstSeen[ids[j]]
	})
	return ids
}

// classifyRoots 把发现与豁免归集到需求根，并确定每个根的覆盖状态。
func (e *engine) classifyRoots() {
	e.allFindings = make([]Finding, 0)
	e.allFindings = append(e.allFindings, e.brokenFindings...)
	e.allFindings = append(e.allFindings, e.cycleFindings...)
	e.allFindings = append(e.allFindings, e.dupFindings...)
	e.allFindings = append(e.allFindings, e.reverseFindings...)
	e.allFindings = append(e.allFindings, e.exemptionFindings...)
	e.allFindings = append(e.allFindings, e.orphanFindings...)

	withdrawnTargets := e.withdrawalTargetSet()
	for i := range e.rootReports {
		root := &e.rootReports[i]
		for _, finding := range e.allFindings {
			owner := e.ownerOfFinding(finding)
			if owner != root.RootID {
				continue
			}
			if finding.Code != "orphan_item" && !containsString(root.IssueCodes, finding.Code) {
				root.IssueCodes = append(root.IssueCodes, finding.Code)
			}
			if finding.Code == "broken_link" {
				for _, linkID := range finding.LinkIDs {
					if !containsString(root.BrokenLinkIDs, linkID) {
						root.BrokenLinkIDs = append(root.BrokenLinkIDs, linkID)
					}
				}
			}
		}
		for _, exemption := range e.exemptionReports {
			if e.closures[root.RootID][exemption.TargetID] {
				root.ExemptionIDs = append(root.ExemptionIDs, exemption.ID)
			}
		}
		root.CoverageState = e.coverageStateFor(root, withdrawnTargets)
	}
}

func (e *engine) ownerOfFinding(finding Finding) string {
	if finding.Code == "orphan_item" {
		return ""
	}
	candidates := make([]string, 0, len(finding.ItemIDs)+len(finding.LinkIDs)+1)
	for _, linkID := range finding.LinkIDs {
		if link := e.linkByID[linkID]; link != nil {
			candidates = append(candidates, link.From, link.To)
		}
	}
	candidates = append(candidates, finding.ItemIDs...)
	if finding.ExemptionID != "" {
		for _, exemption := range e.project.Exemptions {
			if exemption.ID == finding.ExemptionID {
				candidates = append(candidates, exemption.TargetID)
				break
			}
		}
	}
	for _, rootID := range e.rootIDs {
		for _, candidate := range candidates {
			if e.closures[rootID][candidate] {
				return rootID
			}
		}
	}
	return ""
}

func (e *engine) coverageStateFor(root *RootReport, withdrawnTargets map[string]bool) string {
	item := e.items[root.RootID]
	if item.Status == "approximate" {
		return "approximate"
	}
	if withdrawnTargets[root.RootID] && e.hasCreditedExemption(root.RootID) {
		return "withdrawn_exempted"
	}
	anyVerified := false
	allVerified := true
	for _, path := range root.Paths {
		if path.Verified {
			anyVerified = true
		} else {
			allVerified = false
		}
	}
	if anyVerified {
		if allVerified && len(root.IssueCodes) == 0 {
			return "covered"
		}
		return "partial"
	}
	if len(root.IssueCodes) > 0 {
		return "conflicted"
	}
	return "partial"
}

func (e *engine) hasCreditedExemption(rootID string) bool {
	for _, exemption := range e.exemptionReports {
		if exemption.Valid && exemption.TargetID == rootID {
			return true
		}
	}
	return false
}

func (e *engine) withdrawalTargetSet() map[string]bool {
	targets := make(map[string]bool, len(e.project.Withdrawals))
	for _, withdrawal := range e.project.Withdrawals {
		targets[withdrawal.TargetID] = true
	}
	return targets
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func roundOne(value float64) float64 {
	return math.Round(value*10) / 10
}
