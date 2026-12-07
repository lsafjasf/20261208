package router

import (
	"container/heap"
	"math"
	"sort"

	"emergencyroute/internal/domain"
)

// Graph 是某一时刻本地 mock 路网的快照。
type Graph struct {
	adj map[string][]domain.Edge
}

// NewGraph 用边集合构造有向图快照。
func NewGraph(edges []domain.Edge) *Graph {
	g := &Graph{adj: make(map[string][]domain.Edge)}
	for _, edge := range edges {
		g.adj[edge.From] = append(g.adj[edge.From], edge)
	}
	for from := range g.adj {
		sort.Slice(g.adj[from], func(i, j int) bool {
			if g.adj[from][i].To != g.adj[from][j].To {
				return g.adj[from][i].To < g.adj[from][j].To
			}
			return g.adj[from][i].ID < g.adj[from][j].ID
		})
	}
	return g
}

type pqItem struct {
	node  string
	cost  float64
	index int
}

type priorityQueue []pqItem

func (q priorityQueue) Len() int { return len(q) }
func (q priorityQueue) Less(i, j int) bool {
	if q[i].cost != q[j].cost {
		return q[i].cost < q[j].cost
	}
	return q[i].node < q[j].node
}
func (q priorityQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }

func (q *priorityQueue) Push(x any) {
	*q = append(*q, x.(pqItem))
}

func (q *priorityQueue) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]
	return last
}

// Find 执行 Dijkstra 寻路；blocked 边不可通行，找不到时返回 nil。
func (g *Graph) Find(origin, destination string) *domain.Route {
	dist := map[string]float64{origin: 0}
	prev := map[string]domain.Edge{}
	visited := map[string]bool{}

	queue := &priorityQueue{{node: origin, cost: 0}}
	heap.Init(queue)

	for queue.Len() > 0 {
		current := heap.Pop(queue).(pqItem)
		if visited[current.node] {
			continue
		}
		visited[current.node] = true
		if current.node == destination {
			break
		}
		for _, edge := range g.adj[current.node] {
			weight, open := edge.EffectiveWeight()
			if !open {
				continue
			}
			next := current.cost + weight
			best, known := dist[edge.To]
			if !known || next < best {
				dist[edge.To] = next
				prev[edge.To] = edge
				heap.Push(queue, pqItem{node: edge.To, cost: next})
			}
		}
	}

	if _, reachable := dist[destination]; !reachable {
		return nil
	}

	var reversed []domain.Edge
	node := destination
	for node != origin {
		edge, ok := prev[node]
		if !ok {
			return nil
		}
		reversed = append(reversed, edge)
		node = edge.From
	}

	route := &domain.Route{TotalCost: math.Round(dist[destination]*100) / 100}
	for i := len(reversed) - 1; i >= 0; i-- {
		edge := reversed[i]
		weight, _ := edge.EffectiveWeight()
		route.EdgeIDs = append(route.EdgeIDs, edge.ID)
		route.Steps = append(route.Steps, domain.RouteStep{
			EdgeID:     edge.ID,
			From:       edge.From,
			To:         edge.To,
			Congestion: edge.Congestion,
			Weight:     math.Round(weight*100) / 100,
			Source:     edge.Source,
		})
	}
	return route
}

// SameRoute 判断两条路线是否由同一组边组成（顺序敏感）。
func SameRoute(a, b *domain.Route) bool {
	if a == nil || b == nil {
		return a == b
	}
	if len(a.EdgeIDs) != len(b.EdgeIDs) {
		return false
	}
	for i := range a.EdgeIDs {
		if a.EdgeIDs[i] != b.EdgeIDs[i] {
			return false
		}
	}
	return true
}
