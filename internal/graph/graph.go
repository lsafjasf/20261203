// Package graph implements directed-graph operations over session branches.
// Fork edges come from Branch.ParentID; merges add edges via MergeEdge.
// The resulting structure is a DAG rooted at the initial session branch.
package graph

import (
	"branchd/internal/domain"
)

// Graph provides ancestry and traversal queries over branches and merges.
type Graph struct {
	nodes  map[string]*domain.Branch
	child  map[string][]string
	merges []domain.MergeEdge
}

// New builds a graph from persisted branches and merge edges.
func New(branches []domain.Branch, merges []domain.MergeEdge) *Graph {
	g := &Graph{
		nodes:  make(map[string]*domain.Branch, len(branches)),
		child:  make(map[string][]string),
		merges: merges,
	}
	for i := range branches {
		b := branches[i]
		g.nodes[b.ID] = &b
		if b.ParentID != "" {
			g.child[b.ParentID] = append(g.child[b.ParentID], b.ID)
		}
	}
	for _, m := range merges {
		if m.Status == "resolved" {
			g.child[m.SourceID] = append(g.child[m.SourceID], m.TargetID)
		}
	}
	return g
}

// Has reports whether id is a known branch node.
func (g *Graph) Has(id string) bool {
	_, ok := g.nodes[id]
	return ok
}

// Ancestors returns id itself plus every branch reachable through parent and
// incoming-merge edges.
func (g *Graph) Ancestors(id string) map[string]bool {
	seen := map[string]bool{}
	queue := []string{id}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		node, ok := g.nodes[cur]
		if !ok {
			continue
		}
		if node.ParentID != "" {
			queue = append(queue, node.ParentID)
		}
		for _, m := range g.merges {
			if m.TargetID == cur && m.Status == "resolved" {
				queue = append(queue, m.SourceID)
			}
		}
	}
	return seen
}

// MergeBase returns the deepest common ancestor of a and b. A DAG may have
// several lowest common ancestors; when that happens the deepest one is used
// and the full set is returned for callers that need it.
func (g *Graph) MergeBase(a, b string) (string, []string, bool) {
	aAncestors := g.Ancestors(a)
	bAncestors := g.Ancestors(b)
	common := map[string]bool{}
	for id := range aAncestors {
		if bAncestors[id] {
			common[id] = true
		}
	}
	if len(common) == 0 {
		return "", nil, false
	}
	lowest := make([]string, 0, len(common))
	for id := range common {
		isLowest := true
		for _, childID := range g.child[id] {
			if common[childID] {
				isLowest = false
				break
			}
		}
		if isLowest {
			lowest = append(lowest, id)
		}
	}
	deepest := lowest[0]
	for _, id := range lowest[1:] {
		if g.Depth(id) > g.Depth(deepest) {
			deepest = id
		}
	}
	return deepest, lowest, true
}

// Depth is the longest path from a root to id, following child edges.
func (g *Graph) Depth(id string) int {
	memo := map[string]int{}
	var walk func(string) int
	walk = func(cur string) int {
		if d, ok := memo[cur]; ok {
			return d
		}
		node, ok := g.nodes[cur]
		depth := 0
		if ok && node.ParentID != "" {
			depth = walk(node.ParentID) + 1
		}
		for _, m := range g.merges {
			if m.TargetID == cur && m.Status == "resolved" {
				if d := walk(m.SourceID) + 1; d > depth {
					depth = d
				}
			}
		}
		memo[cur] = depth
		return depth
	}
	return walk(id)
}

// Topological returns branch ids with every ancestor preceding its descendants.
func (g *Graph) Topological() ([]string, error) {
	indegree := map[string]int{}
	for id := range g.nodes {
		indegree[id] = 0
	}
	parents := map[string][]string{}
	for id, node := range g.nodes {
		if node.ParentID != "" {
			parents[id] = append(parents[id], node.ParentID)
		}
	}
	for _, m := range g.merges {
		if m.Status == "resolved" {
			parents[m.TargetID] = append(parents[m.TargetID], m.SourceID)
		}
	}
	queue := []string{}
	for id := range g.nodes {
		indegree[id] = len(parents[id])
		if indegree[id] == 0 {
			queue = append(queue, id)
		}
	}
	var order []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		order = append(order, cur)
		for _, childID := range g.child[cur] {
			indegree[childID]--
			if indegree[childID] == 0 {
				queue = append(queue, childID)
			}
		}
	}
	if len(order) != len(g.nodes) {
		return nil, ErrCycle
	}
	return order, nil
}

// Edges exposes plain node/edge structures for graph rendering clients.
type Edge struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Kind    string `json:"kind"`
	MergeID string `json:"mergeId,omitempty"`
}

// View is the serializable branch graph sent to the browser.
type View struct {
	Nodes []domain.Branch `json:"nodes"`
	Edges []Edge          `json:"edges"`
}

// RenderView builds the graph view for one session.
func (g *Graph) RenderView(sessionID string, branches []domain.Branch) View {
	view := View{Nodes: []domain.Branch{}, Edges: []Edge{}}
	for _, b := range branches {
		if b.SessionID != sessionID {
			continue
		}
		view.Nodes = append(view.Nodes, b)
		if b.ParentID != "" {
			view.Edges = append(view.Edges, Edge{From: b.ParentID, To: b.ID, Kind: "fork"})
		}
	}
	for _, m := range g.merges {
		if m.SessionID != sessionID {
			continue
		}
		view.Edges = append(view.Edges, Edge{
			From: m.SourceID, To: m.TargetID, Kind: "merge", MergeID: m.ID,
		})
	}
	return view
}
