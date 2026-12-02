// Package graph builds and queries the configuration dependency graph.
// It uses only the Go standard library and holds no external dependencies.
package graph

import (
	"errors"
	"fmt"

	"configservice/internal/domain"
)

// ErrCycle is returned when the dependency graph contains a cycle.
var ErrCycle = errors.New("dependency cycle detected")

// Graph is the adjacency representation of config dependencies.
type Graph struct {
	// Deps maps an item to the items it directly depends on.
	Deps map[string][]string
	// Downstream maps an item to the items that directly depend on it.
	Downstream map[string][]string
	Items      map[string]*domain.ConfigItem
}

// Build constructs a graph from the current set of config items.
func Build(items map[string]*domain.ConfigItem) *Graph {
	g := &Graph{
		Deps:       map[string][]string{},
		Downstream: map[string][]string{},
		Items:      items,
	}
	for key, item := range items {
		g.Deps[key] = append([]string(nil), item.DependsOn...)
		for _, dep := range item.DependsOn {
			g.Downstream[dep] = append(g.Downstream[dep], key)
		}
	}
	return g
}

// TopoSort returns items in dependency order: every item appears after the
// items it depends on. Missing dependency keys are reported as an error.
func (g *Graph) TopoSort() ([]string, error) {
	indegree := map[string]int{}
	for key := range g.Items {
		indegree[key] = 0
	}
	for key, deps := range g.Deps {
		for _, dep := range deps {
			if _, ok := g.Items[dep]; !ok {
				return nil, fmt.Errorf("item %q depends on missing item %q", key, dep)
			}
			indegree[key]++
		}
	}

	queue := make([]string, 0, len(indegree))
	for key, degree := range indegree {
		if degree == 0 {
			queue = append(queue, key)
		}
	}

	order := make([]string, 0, len(g.Items))
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		order = append(order, current)
		for _, child := range g.Downstream[current] {
			indegree[child]--
			if indegree[child] == 0 {
				queue = append(queue, child)
			}
		}
	}

	if len(order) != len(g.Items) {
		return nil, ErrCycle
	}
	return order, nil
}

// Affected returns every item that transitively depends on root, including
// root itself. The result is ordered from the root outward along the graph.
func (g *Graph) Affected(roots ...string) []string {
	visited := map[string]bool{}
	order := make([]string, 0)
	queue := append([]string(nil), roots...)
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] {
			continue
		}
		if _, ok := g.Items[current]; !ok {
			continue
		}
		visited[current] = true
		order = append(order, current)
		for _, next := range g.Downstream[current] {
			if !visited[next] {
				queue = append(queue, next)
			}
		}
	}
	return order
}

// PathsTo returns the dependency chains from an item back to the root item.
// Each returned slice starts at root and ends at itemKey.
func (g *Graph) PathsTo(root, itemKey string) [][]string {
	paths := make([][]string, 0)
	var walk func(string, []string, map[string]bool)
	walk = func(current string, trail []string, seen map[string]bool) {
		if current == itemKey {
			path := append([]string(nil), trail...)
			paths = append(paths, path)
			return
		}
		for _, next := range g.Downstream[current] {
			if seen[next] {
				continue
			}
			seen[next] = true
			walk(next, append(trail, next), seen)
			seen[next] = false
		}
	}
	if _, ok := g.Items[root]; ok {
		walk(root, []string{root}, map[string]bool{root: true})
	}
	return paths
}

// Upstream returns the transitive dependencies of an item (what it relies on).
func (g *Graph) Upstream(itemKey string) []string {
	visited := map[string]bool{}
	order := make([]string, 0)
	queue := append([]string(nil), g.Deps[itemKey]...)
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] {
			continue
		}
		visited[current] = true
		order = append(order, current)
		queue = append(queue, g.Deps[current]...)
	}
	return order
}
