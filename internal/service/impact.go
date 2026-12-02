package service

import (
	"fmt"
	"sort"
	"strings"

	"example.com/codexplain/internal/domain"
)

type impactSummary struct {
	Affected  []domain.ImpactReason
	Unchanged int
	Added     int
	Removed   int
}

func (s *Service) applySnapshot(next *domain.Snapshot) impactSummary {
	old := s.state.Snapshot
	reasons := make(map[string][]string)
	if old != nil {
		oldSymbols := symbolMap(old)
		newSymbols := symbolMap(next)
		for id, nextSymbol := range newSymbols {
			oldSymbol, ok := oldSymbols[id]
			if !ok {
				continue
			}
			appendSymbolReasons(reasons, id, oldSymbol, nextSymbol, old, next)
			if oldFile, exists := old.Files[nextSymbol.File]; exists {
				if newFile, found := next.Files[nextSymbol.File]; found && oldFile.Digest != newFile.Digest {
					reasons[id] = append(reasons[id], fmt.Sprintf("文件版本 %d→%d", oldFile.Version, newFile.Version))
				}
			} else {
				reasons[id] = append(reasons[id], "说明绑定的文件已移动或替换")
			}
		}
		for id, explanation := range s.state.Explanations {
			if _, ok := newSymbols[id]; !ok {
				reasons[id] = append(reasons[id], "符号已删除或不再出现在当前快照中")
				makeStale(explanation, "符号已从符号图移除")
				continue
			}
		}
		appendDependencyReasons(reasons, old, next)
	}
	propagateCallers(reasons, old, next)

	affected := make(map[string][]string)
	for id, messages := range reasons {
		explanation := s.state.Explanations[id]
		if explanation == nil {
			continue
		}
		affected[id] = messages
		explanation.Status = "stale"
		explanation.Cache.Status = "stale"
		explanation.Cache.Reason = joinReasons(messages)
		explanation.UpdatedAt = now()
		explanation.Binding.GraphDigest = localGraphDigest(next, id)
	}
	summary := impactSummary{}
	for id, messages := range affected {
		summary.Affected = append(summary.Affected, domain.ImpactReason{
			SymbolID: id, Reasons: uniqueStrings(messages),
		})
	}
	sort.Slice(summary.Affected, func(i, j int) bool {
		return summary.Affected[i].SymbolID < summary.Affected[j].SymbolID
	})
	summary.Unchanged = len(s.state.Explanations) - len(affected)
	oldIDs := symbolMap(old)
	newIDs := symbolMap(next)
	for id := range newIDs {
		if _, ok := oldIDs[id]; !ok {
			summary.Added++
		}
	}
	for id := range oldIDs {
		if _, ok := newIDs[id]; !ok {
			summary.Removed++
		}
	}
	s.state.Snapshot = next
	return summary
}

func symbolMap(snapshot *domain.Snapshot) map[string]domain.Symbol {
	result := make(map[string]domain.Symbol)
	if snapshot == nil {
		return result
	}
	for _, symbol := range snapshot.Graph.Symbols {
		result[symbol.ID] = symbol
	}
	return result
}

func appendSymbolReasons(reasons map[string][]string, id string, old, next domain.Symbol, oldSnapshot, nextSnapshot *domain.Snapshot) {
	switch {
	case old.Name != next.Name:
		reasons[id] = append(reasons[id], fmt.Sprintf("符号重命名 %s→%s", old.Name, next.Name))
	case old.File != next.File:
		reasons[id] = append(reasons[id], fmt.Sprintf("符号移动 %s→%s", old.File, next.File))
	case old.CodeDigest != next.CodeDigest:
		reasons[id] = append(reasons[id], "符号实现发生变化")
	case old.Signature != next.Signature:
		reasons[id] = append(reasons[id], "函数签名发生变化")
	}
	if old.StartLine != next.StartLine || old.EndLine != next.EndLine {
		reasons[id] = append(reasons[id], fmt.Sprintf("行号 %d-%d→%d-%d", old.StartLine, old.EndLine, next.StartLine, next.EndLine))
	}
}

func appendDependencyReasons(reasons map[string][]string, old, next *domain.Snapshot) {
	if old == nil || old.Dependencies.Digest == next.Dependencies.Digest {
		return
	}
	for _, symbol := range next.Graph.Symbols {
		for _, name := range symbol.DependencyRefs {
			oldDep, oldOK := old.Dependencies.Dependencies[name]
			newDep, newOK := next.Dependencies.Dependencies[name]
			if oldOK && newOK && oldDep.Version == newDep.Version {
				continue
			}
			message := fmt.Sprintf("依赖 %s 快照发生变化", name)
			if oldOK && newOK {
				message = fmt.Sprintf("依赖 %s %s→%s", name, oldDep.Version, newDep.Version)
			}
			reasons[symbol.ID] = append(reasons[symbol.ID], message)
		}
	}
}

func propagateCallers(reasons map[string][]string, old, next *domain.Snapshot) {
	if next == nil {
		return
	}
	symbols := symbolMap(next)
	reverse := make(map[string][]string)
	for _, edge := range next.Graph.Edges {
		if edge.Kind == "calls" {
			reverse[edge.To] = append(reverse[edge.To], edge.From)
		}
	}
	if old != nil {
		oldSymbols := symbolMap(old)
		for _, edge := range next.Graph.Edges {
			if edge.Kind != "calls" {
				continue
			}
			from, fromOK := symbols[edge.From]
			to, toOK := symbols[edge.To]
			oldTo, oldOK := oldSymbols[edge.To]
			if fromOK && toOK && oldOK && oldTo.CodeDigest != to.CodeDigest {
				reasons[from.ID] = append(reasons[from.ID], fmt.Sprintf("调用的 %s 实现发生变化", to.Name))
			}
		}
	}
	queue := make([]string, 0, len(reasons))
	for id := range reasons {
		queue = append(queue, id)
	}
	sort.Strings(queue)
	seen := make(map[string]bool)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, caller := range reverse[id] {
			reason := fmt.Sprintf("调用链受 %s 影响", symbols[id].Name)
			reasons[caller] = append(reasons[caller], reason)
			queue = append(queue, caller)
		}
	}
}

func makeStale(explanation *domain.Explanation, reason string) {
	explanation.Status = "stale"
	explanation.Cache.Status = "stale"
	explanation.Cache.Reason = reason
	explanation.UpdatedAt = now()
}

func joinReasons(reasons []string) string {
	return strings.Join(uniqueStrings(reasons), "；")
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
