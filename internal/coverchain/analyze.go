package coverchain

import (
	"fmt"
	"strings"
)

// engine 持有一次分析过程中的索引、中间结论与输出切片。
type engine struct {
	project *Project

	items     map[string]*Item
	itemOrder []string
	linkByID  map[string]*Link

	endpointValid map[string]bool
	excluded      map[string]string // linkID -> 排除原因
	closingEdges  map[string]bool

	active       []*Link
	activeByFrom map[string][]*Link

	rootIDs []string

	brokenFindings    []Finding
	cycleFindings     []Finding
	dupFindings       []Finding
	reverseFindings   []Finding
	exemptionFindings []Finding
	orphanFindings    []Finding
	allFindings       []Finding

	brokenLinks []*Link

	orphanComponents [][]string
	orphanChainID    map[string]string
	orphanItemSet    map[string]bool

	exemptionReports []ExemptionReport

	closures    map[string]map[string]bool
	pathsByRoot map[string][]PathReport
	rootReports []RootReport
	chains      []ChainReport

	metrics Metrics
}

// Analyze 对本地 mock 工程执行全部检查与覆盖计算。
func Analyze(project *Project, generatedAt string) (*Bundle, error) {
	e := &engine{
		project:       project,
		items:         make(map[string]*Item, len(project.Items)),
		linkByID:      make(map[string]*Link, len(project.Links)),
		endpointValid: make(map[string]bool),
		excluded:      make(map[string]string),
		closingEdges:  make(map[string]bool),
		activeByFrom:  make(map[string][]*Link),
		orphanChainID: make(map[string]string),
		orphanItemSet: make(map[string]bool),
		closures:      make(map[string]map[string]bool),
		pathsByRoot:   make(map[string][]PathReport),
	}
	e.index()
	e.checkBrokenLinks()
	e.checkDuplicateLinks()
	e.checkReversedLinks()
	e.buildActiveGraph()
	e.detectCycles()
	e.detectOrphans()
	e.validateExemptions()
	e.buildRootPaths()
	e.buildWithdrawalChains()
	e.classifyRoots()
	e.buildMetrics()
	return e.assemble(generatedAt), nil
}

func (e *engine) index() {
	for i := range e.project.Items {
		item := &e.project.Items[i]
		e.items[item.ID] = item
		e.itemOrder = append(e.itemOrder, item.ID)
	}
	for i := range e.project.Links {
		link := &e.project.Links[i]
		e.linkByID[link.ID] = link
	}
	for _, item := range e.project.Items {
		if item.Stage == StageRequirement && item.Root {
			e.rootIDs = append(e.rootIDs, item.ID)
		}
	}
	sortStrings(e.rootIDs)
}

// checkBrokenLinks 检查端点稳定标识是否存在；断链不进入传播图。
func (e *engine) checkBrokenLinks() {
	for i := range e.project.Links {
		link := &e.project.Links[i]
		_, fromOK := e.items[link.From]
		_, toOK := e.items[link.To]
		if fromOK && toOK {
			e.endpointValid[link.ID] = true
			continue
		}
		missing := link.To
		if toOK {
			missing = link.From
		}
		message := fmt.Sprintf(
			"链接 %s（%s -> %s）失效：稳定标识 %s 不存在",
			link.ID, link.From, link.To, missing,
		)
		e.brokenFindings = append(e.brokenFindings, Finding{
			Code:     "broken_link",
			Severity: "error",
			Message:  message,
			ItemIDs:  []string{missing},
			LinkIDs:  []string{link.ID},
		})
		e.brokenLinks = append(e.brokenLinks, link)
	}
}

type linkGroup struct {
	from    string
	to      string
	members []*Link
}

// checkDuplicateLinks 检查同一有向端点上的多关系冲突；保留文件首条为基准。
func (e *engine) checkDuplicateLinks() {
	groups := make([]*linkGroup, 0)
	byKey := make(map[string]*linkGroup)
	for i := range e.project.Links {
		link := &e.project.Links[i]
		if !e.endpointValid[link.ID] {
			continue
		}
		key := link.From + "\x00" + link.To
		group := byKey[key]
		if group == nil {
			group = &linkGroup{from: link.From, to: link.To}
			byKey[key] = group
			groups = append(groups, group)
		}
		group.members = append(group.members, link)
	}
	for _, group := range groups {
		if len(group.members) <= 1 {
			continue
		}
		relations := distinctRelations(group.members)
		if len(relations) <= 1 {
			for _, member := range group.members[1:] {
				e.excluded[member.ID] = "duplicate_same_relation"
			}
			continue
		}
		linkIDs := make([]string, 0, len(group.members))
		for _, member := range group.members {
			linkIDs = append(linkIDs, member.ID)
		}
		message := fmt.Sprintf(
			"端点 %s -> %s 上的链接 %s 关系冲突（%s）；保留文件中首条 %s 为基准，其余不参与传播",
			group.from, group.to, strings.Join(linkIDs, ", "),
			strings.Join(relations, "/"), group.members[0].ID,
		)
		e.dupFindings = append(e.dupFindings, Finding{
			Code:     "conflict_duplicate_link",
			Severity: "error",
			Message:  message,
			ItemIDs:  []string{group.from, group.to},
			LinkIDs:  linkIDs,
		})
		for _, member := range group.members[1:] {
			e.excluded[member.ID] = "conflict_duplicate_link"
		}
	}
}

var forwardRelations = map[string]bool{
	"derives":    true,
	"decomposes": true,
	"implements": true,
	"verifies":   true,
}

// checkReversedLinks 检查正向阶段关系是否逆阶段方向连接。
func (e *engine) checkReversedLinks() {
	for i := range e.project.Links {
		link := &e.project.Links[i]
		if !e.endpointValid[link.ID] || e.excluded[link.ID] != "" {
			continue
		}
		if !forwardRelations[link.Relation] {
			continue
		}
		from := e.items[link.From]
		to := e.items[link.To]
		if stageRank[from.Stage] <= stageRank[to.Stage] {
			continue
		}
		message := fmt.Sprintf(
			"链接 %s 阶段方向冲突：%s(%s) -> %s(%s) 不符合 %s 正向阶段顺序",
			link.ID, link.From, from.Stage, link.To, to.Stage, link.Relation,
		)
		e.reverseFindings = append(e.reverseFindings, Finding{
			Code:     "conflict_reversed_link",
			Severity: "error",
			Message:  message,
			ItemIDs:  []string{link.From, link.To},
			LinkIDs:  []string{link.ID},
		})
		e.excluded[link.ID] = "conflict_reversed_link"
	}
}

// buildActiveGraph 汇总可参与传播的链接并按文件顺序建立出边表。
func (e *engine) buildActiveGraph() {
	for i := range e.project.Links {
		link := &e.project.Links[i]
		if !e.endpointValid[link.ID] {
			continue
		}
		if e.excluded[link.ID] != "" {
			continue
		}
		e.active = append(e.active, link)
		e.activeByFrom[link.From] = append(e.activeByFrom[link.From], link)
	}
}

// traversalAdj 返回排除成环闭合边后的传播出边。
func (e *engine) traversalAdj() map[string][]*Link {
	adj := make(map[string][]*Link, len(e.activeByFrom))
	for from, links := range e.activeByFrom {
		for _, link := range links {
			if e.closingEdges[link.ID] {
				continue
			}
			adj[from] = append(adj[from], link)
		}
	}
	return adj
}

func distinctRelations(links []*Link) []string {
	seen := make(map[string]bool, len(links))
	relations := make([]string, 0, len(links))
	for _, link := range links {
		if seen[link.Relation] {
			continue
		}
		seen[link.Relation] = true
		relations = append(relations, link.Relation)
	}
	return relations
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j-1] > values[j]; j-- {
			values[j-1], values[j] = values[j], values[j-1]
		}
	}
}
