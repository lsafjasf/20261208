package coverchain

import (
	"fmt"
	"sort"
	"strings"
)

// detectCycles 从每个需求根做 DFS，把回边识别为闭合边并报告环。
// 闭合边不参与传播，环上其余边构成根报告里的路径。
func (e *engine) detectCycles() {
	adj := e.traversalAdj()
	visited := make(map[string]bool)
	reported := make(map[string]bool)

	var visit func(node string, pathNodes []string, pathEdges []*Link, onStack map[string]bool)
	visit = func(node string, pathNodes []string, pathEdges []*Link, onStack map[string]bool) {
		visited[node] = true
		for _, edge := range adj[node] {
			target := edge.To
			if idx := indexOfString(pathNodes, target); idx >= 0 {
				cycleNodes := append([]string{}, pathNodes[idx:]...)
				cycleLinkIDs := make([]string, 0, len(pathEdges)-idx+1)
				for _, used := range pathEdges[idx:] {
					cycleLinkIDs = append(cycleLinkIDs, used.ID)
				}
				cycleLinkIDs = append(cycleLinkIDs, edge.ID)
				signature := strings.Join(cycleLinkIDs, "|")
				if !reported[signature] {
					reported[signature] = true
					e.closingEdges[edge.ID] = true
					message := fmt.Sprintf(
						"稳定标识链接成环：%s -> %s（闭合边 %s），环上节点 [%s]，环上链接 [%s]；闭合边不参与传播",
						edge.From, edge.To, edge.ID,
						strings.Join(cycleNodes, ", "),
						strings.Join(cycleLinkIDs, ", "),
					)
					e.cycleFindings = append(e.cycleFindings, Finding{
						Code:     "conflict_cycle",
						Severity: "error",
						Message:  message,
						ItemIDs:  cycleNodes,
						LinkIDs:  cycleLinkIDs,
					})
				}
				continue
			}
			if visited[target] {
				continue
			}
			nextStack := make(map[string]bool, len(onStack)+1)
			for key := range onStack {
				nextStack[key] = true
			}
			nextStack[target] = true
			visit(target,
				append(append([]string{}, pathNodes...), target),
				append(append([]*Link{}, pathEdges...), edge),
				nextStack,
			)
		}
	}

	for _, root := range e.rootIDs {
		if visited[root] {
			continue
		}
		visit(root, []string{root}, nil, map[string]bool{root: true})
	}
}

// detectOrphans 用有效链接的无向连通分量找出无法追溯到任何需求根的组件。
func (e *engine) detectOrphans() {
	adj := e.traversalAdj()
	undirected := make(map[string]map[string]bool)
	addEdge := func(a, b string) {
		if undirected[a] == nil {
			undirected[a] = make(map[string]bool)
		}
		if undirected[b] == nil {
			undirected[b] = make(map[string]bool)
		}
		undirected[a][b] = true
		undirected[b][a] = true
	}
	for from, links := range adj {
		for _, link := range links {
			addEdge(from, link.To)
		}
	}

	seen := make(map[string]bool)
	componentIndex := 0
	for _, start := range e.itemOrder {
		if seen[start] {
			continue
		}
		component := make([]string, 0)
		queue := []string{start}
		seen[start] = true
		for len(queue) > 0 {
			node := queue[0]
			queue = queue[1:]
			component = append(component, node)
			for neighbor := range undirected[node] {
				if !seen[neighbor] {
					seen[neighbor] = true
					queue = append(queue, neighbor)
				}
			}
		}
		if componentHasRoot(e.items, component) {
			continue
		}
		componentIndex++
		chainID := fmt.Sprintf("ORPHAN-%d", componentIndex)
		sort.Slice(component, func(i, j int) bool {
			ri, rj := stageRank[e.items[component[i]].Stage], stageRank[e.items[component[j]].Stage]
			if ri != rj {
				return ri < rj
			}
			return component[i] < component[j]
		})
		e.orphanComponents = append(e.orphanComponents, component)
		for _, id := range component {
			e.orphanChainID[id] = chainID
			e.orphanItemSet[id] = true
			item := e.items[id]
			message := fmt.Sprintf(
				"孤立项 %s（%s：%s）无法通过有效链接追溯到任何需求根，其完成状态不计入真实覆盖",
				id, item.Stage, item.Title,
			)
			e.orphanFindings = append(e.orphanFindings, Finding{
				Code:     "orphan_item",
				Severity: "warning",
				Message:  message,
				ChainID:  chainID,
				ItemIDs:  []string{id},
			})
		}
	}
}

func componentHasRoot(items map[string]*Item, component []string) bool {
	for _, id := range component {
		if item, ok := items[id]; ok && item.Stage == StageRequirement && item.Root {
			return true
		}
	}
	return false
}

// validateExemptions 校验剩余覆盖依据与证据稳定标识，产出带结论的豁免报告。
func (e *engine) validateExemptions() {
	for _, exemption := range e.project.Exemptions {
		report := ExemptionReport{
			ID:                     exemption.ID,
			TargetID:               exemption.TargetID,
			Kind:                   exemption.Kind,
			Approver:               exemption.Approver,
			Reason:                 exemption.Reason,
			RemainingCoverageBasis: exemption.RemainingCoverageBasis,
			EvidenceIDs:            append([]string{}, exemption.EvidenceIDs...),
			CreatedAt:              exemption.CreatedAt,
			EvidenceHealthy:        make(map[string]bool, len(exemption.EvidenceIDs)),
		}
		issues := make([]Finding, 0)
		if strings.TrimSpace(exemption.RemainingCoverageBasis) == "" {
			issues = append(issues, Finding{
				Code:        "exemption_missing_basis",
				Severity:    "error",
				Message:     fmt.Sprintf("豁免 %s 未写明剩余覆盖依据 remainingCoverageBasis，不能作为覆盖抵补", exemption.ID),
				ExemptionID: exemption.ID,
			})
		}
		for _, evidenceID := range exemption.EvidenceIDs {
			_, exists := e.items[evidenceID]
			report.EvidenceHealthy[evidenceID] = exists
			if !exists {
				issues = append(issues, Finding{
					Code:        "exemption_unknown_evidence",
					Severity:    "error",
					Message:     fmt.Sprintf("豁免 %s 的证据稳定标识 %s 不存在", exemption.ID, evidenceID),
					ItemIDs:     []string{evidenceID},
					ExemptionID: exemption.ID,
				})
			}
		}
		if len(issues) > 0 {
			report.Valid = false
			report.ValidationIssues = issues
		} else {
			report.Valid = true
		}
		e.exemptionFindings = append(e.exemptionFindings, issues...)
		e.exemptionReports = append(e.exemptionReports, report)
	}
}

func indexOfString(values []string, target string) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return -1
}
