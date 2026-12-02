package main

import (
	"fmt"
	"slices"
	"time"
)

type ReconcileDetail struct {
	FilterID            string   `json:"filterId"`
	Title               string   `json:"title"`
	RecalculatedNodeIDs []string `json:"recalculatedNodeIds"`
	InvalidatedNodeIDs  []string `json:"invalidatedNodeIds"`
	MatchedBefore       int      `json:"matchedBefore"`
	MatchedAfter        int      `json:"matchedAfter"`
	Status              string   `json:"status"`
}

type ReconcileReport struct {
	Kind                   string            `json:"kind"`
	Field                  string            `json:"field,omitempty"`
	Permission             string            `json:"permission,omitempty"`
	AffectedFilters        int               `json:"affectedFilters"`
	RecalculatedConditions int               `json:"recalculatedConditions"`
	Details                []ReconcileDetail `json:"details"`
	At                     time.Time         `json:"at"`
}

func (a *App) ReconcileAll(kind string) ReconcileReport {
	records, state := a.store.Data()
	filters := a.store.ListFilters()
	report := ReconcileReport{Kind: kind, Details: []ReconcileDetail{}, At: time.Now().UTC()}
	for _, filter := range filters {
		if filter.SnapshotID == "" {
			continue
		}
		old, ok := a.store.GetSnapshot(filter.SnapshotID)
		if !ok {
			continue
		}
		next, detail := reconcileSnapshot(filter, old, records, state, kind)
		if len(detail.RecalculatedNodeIDs) == 0 && len(detail.InvalidatedNodeIDs) == 0 {
			continue
		}
		if err := a.store.UpsertSnapshot(next); err != nil {
			continue
		}
		filter.Status = next.StatusForFilter()
		filter.Estimate = makeEstimate(next.TotalCount, next.MatchedCount, statsFromSnapshot(next), next.SourceRevision)
		filter.UpdatedAt = time.Now().UTC()
		if err := a.store.UpsertFilter(filter); err != nil {
			continue
		}
		report.AffectedFilters++
		report.RecalculatedConditions += len(detail.RecalculatedNodeIDs)
		report.Details = append(report.Details, detail)
	}
	return report
}

func reconcileSnapshot(
	filter SavedFilter,
	old Snapshot,
	records []Record,
	state RuntimeState,
	kind string,
) (Snapshot, ReconcileDetail) {
	now := time.Now().UTC()
	next := cloneSnapshot(old)
	next.SourceRevision = state.SourceRevision
	next.FieldVersions = cloneMap(state.FieldVersions)
	next.TotalCount = len(records)
	next.UpdatedAt = now
	next.RecalculatedNodeIDs = []string{}

	detail := ReconcileDetail{
		FilterID: filter.ID, Title: filter.Title, MatchedBefore: old.MatchedCount,
		RecalculatedNodeIDs: []string{}, InvalidatedNodeIDs: []string{},
	}
	leafByID := make(map[string]*leafEval, len(next.LeafResults))
	oldLeafByID := make(map[string]LeafSnapshot, len(old.LeafResults))
	for _, leaf := range old.LeafResults {
		oldLeafByID[leaf.NodeID] = leaf
	}

	for i := range next.LeafResults {
		leaf := &next.LeafResults[i]
		previous := oldLeafByID[leaf.NodeID]
		field, exists := fieldByKey(leaf.Field)
		if !exists {
			markDeniedLeaf(leaf, leafInvalid, "字段已下线", now)
			detail.InvalidatedNodeIDs = append(detail.InvalidatedNodeIDs, leaf.NodeID)
			next.Invalidations = appendUniqueInvalidation(next.Invalidations, Invalidation{
				NodeID: leaf.NodeID, Field: leaf.Field, Kind: leafInvalid,
				Message: "字段已下线，条件失效", PreviousFieldVersion: previous.FieldVersion,
				CurrentFieldVersion: 0, At: now,
			})
			leafByID[leaf.NodeID] = &leafEval{node: findNode(next.Tree, leaf.NodeID), matched: map[string]bool{}}
			continue
		}

		if !permissionAllowed(state, field.Permission) {
			markDeniedLeaf(leaf, leafDenied, "读取权限已撤销", now)
			detail.InvalidatedNodeIDs = append(detail.InvalidatedNodeIDs, leaf.NodeID)
			next.Invalidations = appendUniqueInvalidation(next.Invalidations, Invalidation{
				NodeID: leaf.NodeID, Field: leaf.Field, Kind: leafDenied,
				Message:              fmt.Sprintf("「%s」权限已撤销，条件失效", field.Label),
				PreviousFieldVersion: previous.FieldVersion,
				CurrentFieldVersion:  state.FieldVersions[leaf.Field], At: now,
			})
			leafByID[leaf.NodeID] = &leafEval{node: findNode(next.Tree, leaf.NodeID), matched: map[string]bool{}}
			continue
		}

		versionChanged := leaf.FieldVersion != state.FieldVersions[leaf.Field]
		permissionRestored := leaf.Status == leafDenied
		if versionChanged || permissionRestored {
			node := findNode(next.Tree, leaf.NodeID)
			matched, err := evaluateCondition(node, records)
			if err != nil {
				markDeniedLeaf(leaf, leafInvalid, err.Error(), now)
				detail.InvalidatedNodeIDs = append(detail.InvalidatedNodeIDs, leaf.NodeID)
				leafByID[leaf.NodeID] = &leafEval{node: node, matched: map[string]bool{}}
				continue
			}
			leaf.MatchedIDs = sortedKeys(matched)
			leaf.FieldVersion = state.FieldVersions[leaf.Field]
			leaf.ComputedAt = now
			leaf.Status = leafSourceUpdate
			leaf.Message = fmt.Sprintf("资料版本 v%d → v%d，已增量重算",
				previous.FieldVersion, leaf.FieldVersion)
			if permissionRestored {
				leaf.Status = leafActive
				leaf.Message = "权限已恢复，条件已重算"
				next.Invalidations = removeInvalidations(next.Invalidations, leaf.NodeID, leafDenied, leafInvalid)
				next.Invalidations = appendUniqueInvalidation(next.Invalidations, Invalidation{
					NodeID: leaf.NodeID, Field: leaf.Field, Kind: "permission_restored",
					Message:              fmt.Sprintf("「%s」权限已恢复，条件已重算", field.Label),
					PreviousFieldVersion: previous.FieldVersion,
					CurrentFieldVersion:  leaf.FieldVersion, At: now,
				})
			}
			detail.RecalculatedNodeIDs = append(detail.RecalculatedNodeIDs, leaf.NodeID)
			next.RecalculatedNodeIDs = append(next.RecalculatedNodeIDs, leaf.NodeID)
			if versionChanged {
				next.Invalidations = appendUniqueInvalidation(next.Invalidations, Invalidation{
					NodeID: leaf.NodeID, Field: leaf.Field, Kind: leafSourceUpdate,
					Message:              fmt.Sprintf("「%s」资料已更新，旧快照失效", field.Label),
					PreviousFieldVersion: previous.FieldVersion,
					CurrentFieldVersion:  leaf.FieldVersion, At: now,
				})
			}
			leafByID[leaf.NodeID] = &leafEval{
				node: node, matched: stringSet(leaf.MatchedIDs), ids: slices.Clone(leaf.MatchedIDs),
			}
			continue
		}

		leafByID[leaf.NodeID] = &leafEval{
			node: findNode(next.Tree, leaf.NodeID), matched: stringSet(leaf.MatchedIDs),
			ids: slices.Clone(leaf.MatchedIDs),
		}
	}

	matched := evaluateGroup(next.Tree, leafByID)
	next.ResultIDs = sortedKeys(matched)
	next.MatchedCount = len(next.ResultIDs)
	detail.MatchedAfter = next.MatchedCount
	detail.Status = next.StatusForFilter()
	return next, detail
}

func markDeniedLeaf(leaf *LeafSnapshot, status, message string, at time.Time) {
	leaf.MatchedIDs = []string{}
	leaf.Status = status
	leaf.Message = message
	leaf.ComputedAt = at
}

func findNode(tree *TreeNode, id string) *TreeNode {
	if tree == nil {
		return nil
	}
	if tree.ID == id {
		return tree
	}
	for _, child := range tree.Children {
		if found := findNode(child, id); found != nil {
			return found
		}
	}
	return nil
}

func stringSet(values []string) map[string]bool {
	result := make(map[string]bool, len(values))
	for _, value := range values {
		result[value] = true
	}
	return result
}

func appendUniqueInvalidation(input []Invalidation, next Invalidation) []Invalidation {
	idx := slices.IndexFunc(input, func(item Invalidation) bool {
		return item.NodeID == next.NodeID && item.Kind == next.Kind
	})
	if idx >= 0 {
		input[idx] = next
		return input
	}
	return append(input, next)
}

func removeInvalidations(input []Invalidation, nodeID string, kinds ...string) []Invalidation {
	result := input[:0]
	for _, item := range input {
		remove := item.NodeID == nodeID && slices.Contains(kinds, item.Kind)
		if !remove {
			result = append(result, item)
		}
	}
	return result
}

func (snapshot Snapshot) StatusForFilter() string {
	for _, leaf := range snapshot.LeafResults {
		if leaf.Status == leafDenied || leaf.Status == leafInvalid {
			return statusNeedsAttention
		}
	}
	if len(snapshot.Invalidations) > 0 {
		return statusUpdated
	}
	return statusReady
}

func statsFromSnapshot(snapshot Snapshot) []ConditionStat {
	result := make([]ConditionStat, 0, len(snapshot.LeafResults))
	for _, leaf := range snapshot.LeafResults {
		result = append(result, ConditionStat{
			NodeID: leaf.NodeID, Matched: len(leaf.MatchedIDs), Status: leaf.Status,
		})
	}
	return result
}
