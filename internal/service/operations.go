package service

import (
	"errors"
	"fmt"

	"readinglist/internal/domain"
	"readinglist/internal/store"
)

// AddResourceRequest 是新增资料的入参，资料类型限定为文章/模板/联系人。
type AddResourceRequest struct {
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	Version     string   `json:"version"`
	MinVersion  string   `json:"minVersion"`
	Goals       []string `json:"goals"`
	Permissions []string `json:"permissions"`
	Score       int      `json:"score"`
}

// StateView 返回持久化状态的只读视图。
func (svc *Service) StateView() domain.State {
	return svc.db.Snapshot()
}

// Changes 返回增量重算记录。
func (svc *Service) Changes() []domain.ChangeRecord {
	return svc.db.Snapshot().Changes
}

// Recommendations 返回某项目的推荐，activeOnly 时只看在架条目。
func (svc *Service) Recommendations(projectID string, activeOnly bool) ([]domain.Recommendation, error) {
	state := svc.db.Snapshot()
	if _, ok := state.Project(projectID); !ok {
		return nil, fmt.Errorf("%w: project %s", store.ErrNotFound, projectID)
	}
	out := make([]domain.Recommendation, 0)
	for _, rec := range state.Recommendations {
		if rec.ProjectID != projectID {
			continue
		}
		if activeOnly && !rec.Active {
			continue
		}
		out = append(out, rec)
	}
	return out, nil
}

// Dismiss 记录忽略理由并撤下条目；固定项需先取消固定才能忽略。
func (svc *Service) Dismiss(recommendationID, reason string) (domain.Recommendation, error) {
	if reason == "" {
		return domain.Recommendation{}, errors.New("忽略理由不能为空")
	}
	err := svc.mutateAndSave(func(st *domain.State) error {
		index, err := findRecommendation(st, recommendationID)
		if err != nil {
			return err
		}
		rec := &st.Recommendations[index]
		if rec.Pinned {
			return errors.New("已固定条目不能被忽略，请先取消固定")
		}
		rec.Dismissed = true
		rec.DismissReason = reason
		rec.Active = false
		rec.RemovedReason = ReasonUserDismissed
		at := nowUTC()
		rec.DismissedAt = &at
		rec.UpdatedAt = at
		return nil
	})
	if err != nil {
		return domain.Recommendation{}, err
	}
	return svc.recommendationByID(recommendationID)
}

// SetPinned 固定/取消固定。固定项在后续约束变化时不会被自动移除。
func (svc *Service) SetPinned(recommendationID string, pinned bool) (domain.Recommendation, error) {
	err := svc.mutateAndSave(func(st *domain.State) error {
		index, err := findRecommendation(st, recommendationID)
		if err != nil {
			return err
		}
		st.Recommendations[index].Pinned = pinned
		st.Recommendations[index].UpdatedAt = nowUTC()
		return nil
	})
	if err != nil {
		return domain.Recommendation{}, err
	}
	return svc.recommendationByID(recommendationID)
}

// RevokePermission 撤销某角色的一项权限，并立即重算相关项目的推荐，
// 命中权限约束的条目当场撤下（固定项除外，仅标注原因）。
func (svc *Service) RevokePermission(projectID, role, permission string) (domain.Project, error) {
	err := svc.mutateAndSave(func(st *domain.State) error {
		index, err := findProject(st, projectID)
		if err != nil {
			return err
		}
		perms := st.Projects[index].Roles[role]
		filtered := perms[:0]
		removed := false
		for _, perm := range perms {
			if perm == permission {
				removed = true
				continue
			}
			filtered = append(filtered, perm)
		}
		if !removed {
			return fmt.Errorf("%w: 角色 %s 未授予权限 %s", store.ErrNotFound, role, permission)
		}
		st.Projects[index].Roles[role] = filtered
		return svc.recomputeLocked(st, recomputeRequest{
			ProjectID: projectID, Trigger: "permission_revoked", Scope: "project",
		})
	})
	if err != nil {
		return domain.Project{}, err
	}
	project, _ := svc.db.Snapshot().Project(projectID)
	return project, nil
}

// SwitchProject 切换阅读清单上下文：立即撤下原项目的在架推荐，
// 并为目标项目生成/刷新推荐；固定项保留但标注约束原因。
func (svc *Service) SwitchProject(fromProjectID, toProjectID string) (domain.ChangeRecord, error) {
	err := svc.mutateAndSave(func(st *domain.State) error {
		if _, err := findProject(st, toProjectID); err != nil {
			return err
		}
		if fromProjectID != "" {
			if _, err := findProject(st, fromProjectID); err != nil {
				return err
			}
			if err := svc.recomputeLocked(st, recomputeRequest{
				ProjectID: fromProjectID, Trigger: "project_switch", Scope: "project",
			}); err != nil {
				return err
			}
		}
		return svc.recomputeLocked(st, recomputeRequest{
			ProjectID: toProjectID, Trigger: "project_switch", Scope: "project",
		})
	})
	if err != nil {
		return domain.ChangeRecord{}, err
	}
	changes := svc.db.Snapshot().Changes
	return changes[len(changes)-1], nil
}

// UpdateProjectStatus 修改项目状态后立即重算，暂停/归档会撤下自动推荐。
func (svc *Service) UpdateProjectStatus(projectID, status string) (domain.Project, error) {
	projectStatus := domain.ProjectStatus(status)
	switch projectStatus {
	case domain.ProjectActive, domain.ProjectPaused, domain.ProjectArchived:
	default:
		return domain.Project{}, fmt.Errorf("未知项目状态: %s", status)
	}
	err := svc.mutateAndSave(func(st *domain.State) error {
		index, err := findProject(st, projectID)
		if err != nil {
			return err
		}
		st.Projects[index].Status = projectStatus
		return svc.recomputeLocked(st, recomputeRequest{
			ProjectID: projectID, Trigger: "project_status_changed", Scope: "project",
		})
	})
	if err != nil {
		return domain.Project{}, err
	}
	project, _ := svc.db.Snapshot().Project(projectID)
	return project, nil
}

// AddResource 新增资料到本地资料池，然后只重算该资料对应的受影响条目，
// 其他推荐条目不参与计算、保持原样。
func (svc *Service) AddResource(req AddResourceRequest) (domain.Resource, error) {
	resourceType := domain.ResourceType(req.Type)
	switch resourceType {
	case domain.TypeArticle, domain.TypeTemplate, domain.TypeContact:
	default:
		return domain.Resource{}, fmt.Errorf("资料类型必须是 article/template/contact，收到 %s", req.Type)
	}
	if req.Title == "" || req.Version == "" {
		return domain.Resource{}, errors.New("title 与 version 不能为空")
	}
	minVersion := req.MinVersion
	if minVersion == "" {
		minVersion = req.Version
	}

	resource := domain.Resource{
		ID: newID(string(resourceType)), Type: resourceType,
		Title: req.Title, Summary: req.Summary,
		Version: req.Version, MinVersion: minVersion,
		Status:      domain.StatusActive,
		Goals:       domain.UniqueStrings(req.Goals),
		Permissions: domain.UniqueStrings(req.Permissions),
		Score:       req.Score, UpdatedAt: nowUTC(),
	}

	err := svc.mutateAndSave(func(st *domain.State) error {
		if _, ok := st.Resource(resource.ID); ok {
			return errors.New("资料 ID 冲突")
		}
		st.Resources = append(st.Resources, resource)
		for _, project := range st.Projects {
			if err := svc.recomputeLocked(st, recomputeRequest{
				ProjectID: project.ID, Trigger: "resource_added",
				Scope: "resource", ResourceID: resource.ID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return domain.Resource{}, err
	}
	saved, _ := svc.db.Snapshot().Resource(resource.ID)
	return saved, nil
}

func (svc *Service) recommendationByID(id string) (domain.Recommendation, error) {
	state := svc.db.Snapshot()
	for _, rec := range state.Recommendations {
		if rec.ID == id {
			return rec, nil
		}
	}
	return domain.Recommendation{}, fmt.Errorf("%w: recommendation %s", store.ErrNotFound, id)
}

func (svc *Service) mutateAndSave(mutate func(*domain.State) error) error {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if err := svc.db.Mutate(mutate); err != nil {
		return err
	}
	return svc.db.Save()
}

func findRecommendation(st *domain.State, id string) (int, error) {
	for index := range st.Recommendations {
		if st.Recommendations[index].ID == id {
			return index, nil
		}
	}
	return -1, fmt.Errorf("%w: recommendation %s", store.ErrNotFound, id)
}

func findProject(st *domain.State, id string) (int, error) {
	for index := range st.Projects {
		if st.Projects[index].ID == id {
			return index, nil
		}
	}
	return -1, fmt.Errorf("%w: project %s", store.ErrNotFound, id)
}
