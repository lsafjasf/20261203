package retro

import "sort"

func recalculateAffectedNodes(state *State) {
	labels := make(map[string]string, len(state.Services))
	for _, node := range state.Services {
		labels[node.ID] = node.Label
	}
	dependents := make(map[string][]string, len(state.Dependencies))
	for _, edge := range state.Dependencies {
		dependents[edge.To] = append(dependents[edge.To], edge.From)
	}

	sourcesByNode := make(map[string]map[string]int)
	depths := make(map[string]int)
	claims := append([]SourceClaim(nil), state.SourceClaims...)
	sort.Slice(claims, func(i, j int) bool {
		if claims[i].Source == claims[j].Source {
			return claims[i].Version < claims[j].Version
		}
		return claims[i].Source < claims[j].Source
	})

	for _, claim := range claims {
		roots := dedupeSorted(claim.AffectedNodes)
		for _, root := range roots {
			if _, ok := labels[root]; !ok {
				continue
			}
			if sourcesByNode[root] == nil {
				sourcesByNode[root] = make(map[string]int)
			}
			sourcesByNode[root][claim.Source] = claim.Version
			depths[root] = 0

			queue := []string{root}
			seen := map[string]bool{root: true}
			for len(queue) > 0 {
				current := queue[0]
				queue = queue[1:]
				nextDepth := depths[current] + 1
				for _, caller := range dependents[current] {
					if seen[caller] {
						continue
					}
					seen[caller] = true
					if _, exists := depths[caller]; !exists || nextDepth < depths[caller] {
						depths[caller] = nextDepth
					}
					if sourcesByNode[caller] == nil {
						sourcesByNode[caller] = make(map[string]int)
					}
					sourcesByNode[caller][claim.Source] = claim.Version
					queue = append(queue, caller)
				}
			}
		}
	}

	ids := make([]string, 0, len(sourcesByNode))
	for id := range sourcesByNode {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if depths[ids[i]] == depths[ids[j]] {
			return ids[i] < ids[j]
		}
		return depths[ids[i]] < depths[ids[j]]
	})

	affected := make([]AffectedNode, 0, len(ids))
	for _, id := range ids {
		sources := make([]string, 0, len(sourcesByNode[id]))
		versions := make(map[string]int, len(sourcesByNode[id]))
		for source, version := range sourcesByNode[id] {
			sources = append(sources, source)
			versions[source] = version
		}
		sort.Strings(sources)
		affected = append(affected, AffectedNode{
			NodeID: id, Label: labels[id], Depth: depths[id],
			Sources: sources, SourceVersions: versions,
		})
	}
	state.AffectedNodes = affected
}

func dedupeSorted(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func sameStringSet(a, b []string) bool {
	left := dedupeSorted(a)
	right := dedupeSorted(b)
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
