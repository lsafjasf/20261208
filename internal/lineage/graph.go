package lineage

import "sort"

// Build 根据 mock 注册表构造血缘图。
func Build(reg Registry) *Graph {
	g := &Graph{
		registry: reg,
		outgoing: make(map[string][]Edge),
		incoming: make(map[string][]Edge),
	}
	for _, edge := range reg.Edges {
		g.outgoing[edge.From] = append(g.outgoing[edge.From], edge)
		g.incoming[edge.To] = append(g.incoming[edge.To], edge)
	}
	return g
}

// Dependents 沿血缘反向追溯所有依赖 target 的指标。
// 别名与派生边都视为依赖关系；结果按指标 ID 排序且去重，
// target 自身不出现在结果中。遍历对环安全。
func (g *Graph) Dependents(target string) []string {
	visited := map[string]bool{target: true}
	var result []string
	queue := append([]string(nil), g.upstreamNeighbors(target)...)
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if visited[node] {
			continue
		}
		visited[node] = true
		result = append(result, node)
		queue = append(queue, g.upstreamNeighbors(node)...)
	}
	sort.Strings(result)
	return result
}

// upstreamNeighbors 返回直接依赖 node 的指标，即所有入边的起点。
func (g *Graph) upstreamNeighbors(node string) []string {
	edges := g.incoming[node]
	neighbors := make([]string, 0, len(edges))
	for _, edge := range edges {
		neighbors = append(neighbors, edge.From)
	}
	return neighbors
}

// DependencyPath 沿血缘找出一条从 dependent 到 target 的依赖路径，
// 用于说明 alias/derived 引用是如何被验证到的。
// 返回的切片首元素为 dependent、末元素为 target；不存在路径时返回 nil。
func (g *Graph) DependencyPath(dependent, target string) []string {
	if dependent == target {
		return []string{target}
	}
	enqueued := map[string]bool{dependent: true}
	parent := map[string]string{dependent: ""}
	queue := []string{dependent}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		// 沿 node 的出边前进：node 依赖边的终点，逐步逼近 target。
		for _, edge := range g.outgoing[node] {
			next := edge.To
			if enqueued[next] {
				continue
			}
			enqueued[next] = true
			// parent[next] = node：依赖链上 next 比 node 更靠近 target。
			parent[next] = node
			if next == target {
				return reconstructPath(parent, target)
			}
			queue = append(queue, next)
		}
	}
	return nil
}

func reconstructPath(parent map[string]string, target string) []string {
	var reversed []string
	node := target
	for {
		reversed = append(reversed, node)
		prev, ok := parent[node]
		if !ok || prev == "" {
			break
		}
		node = prev
	}
	path := make([]string, len(reversed))
	for i, node := range reversed {
		path[len(reversed)-1-i] = node
	}
	return path
}

// EdgeKindsOnPath 返回给定依赖路径上各段边的类型，
// 切片长度为 len(path)-1，第 i 个元素对应 path[i] -> path[i+1]。
func (g *Graph) EdgeKindsOnPath(path []string) []EdgeKind {
	if len(path) < 2 {
		return []EdgeKind{}
	}
	kinds := make([]EdgeKind, 0, len(path)-1)
	for i := 0; i+1 < len(path); i++ {
		kinds = append(kinds, g.edgeKind(path[i], path[i+1]))
	}
	return kinds
}

func (g *Graph) edgeKind(from, to string) EdgeKind {
	for _, edge := range g.outgoing[from] {
		if edge.To == to {
			return edge.Kind
		}
	}
	return ""
}
