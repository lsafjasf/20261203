package service

import (
	"fmt"
	"sort"

	"readinglist/internal/domain"
	"readinglist/internal/store"
)

// 忽略/撤下理由使用稳定的机器码，页面再映射为中文说明。
const (
	ReasonNoGoalMatch      = "no_goal_match"
	ReasonPermissionDenied = "permission_denied"
	ReasonVersionTooNew    = "version_too_new"
	ReasonVersionTooOld    = "version_too_old"
	ReasonResourceInvalid  = "resource_invalid"
	ReasonProjectPaused    = "project_paused"
	ReasonProjectArchived  = "project_archived"
	ReasonUserDismissed    = "user_dismissed"
)

type recomputeRequest struct {
	ProjectID  string
	Trigger    string
	Scope      string // project 全量重算 / resource 单资料增量
	ResourceID string
}

type evaluation struct {
	eligible      bool
	reasons       []string
	matchedGoals  []string
	matchedPerms  []string
	removedReason string
}

// evaluate 对单个项目+资料执行四类约束检查，返回是否可推荐与依据明细。
func evaluate(project domain.Project, granted []string, resource domain.Resource) evaluation {
	result := evaluation{
		matchedGoals: domain.Intersect(resource.Goals, project.Goals),
		matchedPerms: domain.Intersect(resource.Permissions, granted),
	}

	if resource.Status != domain.StatusActive {
		result.eligible = false
		result.removedReason = ReasonResourceInvalid
		result.reasons = append(result.reasons,
			fmt.Sprintf("资料状态为 %s，服务端过滤失效资源", resource.Status))
		return result
	}
	if len(result.matchedGoals) == 0 {
		result.removedReason = ReasonNoGoalMatch
		result.reasons = append(result.reasons, "资料目标与项目任务目标无交集")
	}
	if len(result.matchedPerms) != len(resource.Permissions) {
		result.removedReason = ReasonPermissionDenied
		result.reasons = append(result.reasons, "当前角色缺少资料要求的权限")
	}
	if domain.CompareVersion(resource.MinVersion, project.ContextVersion) > 0 {
		result.removedReason = ReasonVersionTooNew
		result.reasons = append(result.reasons,
			fmt.Sprintf("资料要求最低版本 %s，高于上下文版本 %s",
				resource.MinVersion, project.ContextVersion))
	} else if domain.CompareVersion(resource.Version, project.ContextVersion) > 0 {
		result.removedReason = ReasonVersionTooNew
		result.reasons = append(result.reasons,
			fmt.Sprintf("资料版本 %s 新于上下文版本 %s",
				resource.Version, project.ContextVersion))
	}
	if project.Status == domain.ProjectPaused {
		result.removedReason = ReasonProjectPaused
		result.reasons = append(result.reasons, "项目已暂停，撤下全部自动推荐")
	}
	if project.Status == domain.ProjectArchived {
		result.removedReason = ReasonProjectArchived
		result.reasons = append(result.reasons, "项目已归档，撤下全部自动推荐")
	}

	result.eligible = result.removedReason == ""
	if result.eligible {
		result.reasons = []string{
			fmt.Sprintf("命中任务目标 %d 项", len(result.matchedGoals)),
			fmt.Sprintf("满足权限 %d 项", len(result.matchedPerms)),
			fmt.Sprintf("版本 %s 兼容上下文 %s", resource.Version, project.ContextVersion),
		}
	}
	return result
}

// grantedPermissions 汇总项目内全部角色当前仍授予的权限。
func grantedPermissions(project domain.Project) []string {
	var permissions []string
	for _, perms := range project.Roles {
		permissions = append(permissions, perms...)
	}
	return domain.UniqueStrings(permissions)
}

// recomputeLocked 是唯一修改推荐集合的入口。
// scope=resource 时只评估指定资料，其余条目完全不动。
func (svc *Service) recomputeLocked(st *domain.State, req recomputeRequest) error {
	project, ok := st.Project(req.ProjectID)
	if !ok {
		return fmt.Errorf("%w: project %s", store.ErrNotFound, req.ProjectID)
	}
	granted := grantedPermissions(project)

	change := domain.ChangeRecord{
		At: nowUTC(), Trigger: req.Trigger, Scope: req.Scope,
		ProjectID: project.ID, ResourceID: req.ResourceID,
	}
	existing := make(map[string]int)
	for index := range st.Recommendations {
		rec := &st.Recommendations[index]
		if rec.ProjectID == project.ID {
			existing[rec.Resource.ID] = index
		}
	}

	for _, resource := range st.Resources {
		if req.Scope == "resource" && resource.ID != req.ResourceID {
			if index, ok := existing[resource.ID]; ok {
				change.Kept = append(change.Kept, st.Recommendations[index].ID)
			}
			continue
		}
		index, hasRec := existing[resource.ID]
		ev := evaluate(project, granted, resource)

		// 新增资料此前没有条目：无论是否满足约束都创建记录，
		// 不满足约束时以撤下状态保存依据，保证“只重算受影响项”可被审计。
		if !hasRec {
			rec := domain.Recommendation{
				ID: newID("rec"), ProjectID: project.ID, Resource: resource,
				Active: ev.eligible, RemovedReason: ev.removedReason,
				Evidence:  snapshot(project, resource, ev),
				UpdatedAt: nowUTC(),
			}
			st.Recommendations = append(st.Recommendations, rec)
			if ev.eligible {
				change.Added = append(change.Added, rec.ID)
			} else {
				change.Withdrawn = append(change.Withdrawn, rec.ID)
			}
			continue
		}

		switch {
		case ev.eligible:
			rec := &st.Recommendations[index]
			if rec.Dismissed || rec.Pinned {
				change.Kept = append(change.Kept, rec.ID)
				continue
			}
			rec.Active = true
			rec.RemovedReason = ""
			rec.Resource = resource
			rec.Evidence = snapshot(project, resource, ev)
			rec.UpdatedAt = nowUTC()
			change.Recomputed = append(change.Recomputed, rec.ID)
		default:
			rec := &st.Recommendations[index]
			// 已固定条目不能被自动移除：保留并标注约束原因，依据快照不被改写。
			if rec.Pinned {
				rec.RemovedReason = ev.removedReason
				rec.UpdatedAt = nowUTC()
				change.Kept = append(change.Kept, rec.ID)
				continue
			}
			rec.Active = false
			rec.RemovedReason = ev.removedReason
			rec.Resource = resource
			rec.UpdatedAt = nowUTC()
			change.Withdrawn = append(change.Withdrawn, rec.ID)
		}
	}

	sort.SliceStable(st.Recommendations, func(i, j int) bool {
		if st.Recommendations[i].ProjectID != st.Recommendations[j].ProjectID {
			return st.Recommendations[i].ProjectID < st.Recommendations[j].ProjectID
		}
		return st.Recommendations[i].Resource.Score > st.Recommendations[j].Resource.Score
	})
	change.Description = describeChange(req, change)
	st.Changes = append(st.Changes, change)
	return nil
}

func snapshot(project domain.Project, resource domain.Resource, ev evaluation) domain.EvidenceSnapshot {
	return domain.EvidenceSnapshot{
		ResourceVersion: resource.Version,
		ResourceStatus:  string(resource.Status),
		ContextVersion:  project.ContextVersion,
		ProjectStatus:   string(project.Status),
		MatchedGoals:    ev.matchedGoals,
		MatchedPerms:    ev.matchedPerms,
		Reasons:         ev.reasons,
		Score:           resource.Score,
		FrozenAt:        nowUTC(),
	}
}

func describeChange(req recomputeRequest, change domain.ChangeRecord) string {
	switch req.Scope {
	case "resource":
		return fmt.Sprintf("资料 %s 变更，仅重算该资料对应条目；新增 %d、撤下 %d、保留 %d",
			req.ResourceID, len(change.Added), len(change.Withdrawn), len(change.Kept))
	default:
		return fmt.Sprintf("项目 %s 全量评估：新增 %d、重算 %d、撤下 %d、保留 %d",
			req.ProjectID, len(change.Added), len(change.Recomputed),
			len(change.Withdrawn), len(change.Kept))
	}
}
