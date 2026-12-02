package service

import (
	"fmt"
	"time"

	"github.com/lsafjasf/auditserver/internal/domain"
)

// SupplementRequest 是补充材料请求；updates 只会作用于未确认字段。
type SupplementRequest struct {
	ApplicationID string        `json:"applicationId"`
	Title         string        `json:"title"`
	Category      string        `json:"category"`
	UploadedBy    string        `json:"uploadedBy"`
	Note          string        `json:"note"`
	Version       int           `json:"version"`
	Updates       []FieldUpdate `json:"updates"`
}

type FieldUpdate struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// WithdrawRequest 撤回材料；只影响引用该材料的结论。
type WithdrawRequest struct {
	MaterialID string `json:"materialId"`
	Actor      string `json:"actor"`
	Note       string `json:"note"`
}

// Supplement 新增一份材料并尝试更新字段；已确认字段会被整体拒绝，避免部分写入。
func (s *Service) Supplement(req SupplementRequest) (domain.MergedApplication, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := s.findAppIndex(req.ApplicationID)
	if idx < 0 {
		return domain.MergedApplication{}, ErrNotFound
	}
	app := &s.state.Applications[idx]
	if err := checkVersion(app, req.Version); err != nil {
		return domain.MergedApplication{}, err
	}

	for _, u := range req.Updates {
		for _, f := range app.Fields {
			if f.Key == u.Field && f.Confirmed {
				return domain.MergedApplication{}, fmt.Errorf("%w: %s", ErrFieldConfirmed, u.Field)
			}
		}
	}

	now := time.Now().UTC()
	materialID := fmt.Sprintf("MAT-%03d", len(s.state.Materials)+1)
	s.state.Materials[materialID] = domain.Material{
		MaterialID: materialID, Title: req.Title, Category: req.Category,
		UploadedBy: req.UploadedBy, UploadedAt: now,
	}

	for _, u := range req.Updates {
		for fi := range app.Fields {
			f := &app.Fields[fi]
			if f.Key != u.Field {
				continue
			}
			before := f.Value
			f.Value = u.Value
			f.Confirmed = false
			if !contains(f.Values, u.Value) {
				f.Values = append(f.Values, u.Value)
			}
			f.Evidence = appendUnique(f.Evidence, materialID)
			app.History = append(app.History, domain.FieldHistory{
				At: now, Round: app.CurrentRound, Actor: req.UploadedBy,
				Field: u.Field, Action: "supplement", Before: before, After: u.Value,
				Note: req.Note, Evidence: []string{materialID},
			})
		}
	}

	if app.Status == "awaiting_material" {
		app.Status = "open"
	}
	app.Version++
	if err := s.persist(); err != nil {
		return domain.MergedApplication{}, err
	}
	return deepCopyApp(*app), nil
}

// Withdraw 标记材料撤回，并让所有引用它的结论失效、关联字段回到待确认状态。
func (s *Service) Withdraw(req WithdrawRequest) (domain.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	material, ok := s.state.Materials[req.MaterialID]
	if !ok {
		return domain.State{}, ErrNotFound
	}
	if material.Withdrawn {
		return domain.State{}, fmt.Errorf("材料 %s 已处于撤回状态", req.MaterialID)
	}

	now := time.Now().UTC()
	material.Withdrawn = true
	material.WithdrawAt = now
	material.WithdrawNote = req.Note
	s.state.Materials[req.MaterialID] = material

	for ai := range s.state.Applications {
		app := &s.state.Applications[ai]
		affected := false

		for ci := range app.Conclusions {
			c := &app.Conclusions[ci]
			if c.Stale || !contains(c.Evidence, req.MaterialID) {
				continue
			}
			c.Stale = true
			c.StaleReason = fmt.Sprintf("引用的材料 %s 被 %s 撤回", req.MaterialID, req.Actor)
			affected = true
		}

		for fi := range app.Fields {
			f := &app.Fields[fi]
			if !contains(f.Evidence, req.MaterialID) {
				continue
			}
			// 只移除被撤回的引用；若字段没有其他有效证据，则回到待确认。
			f.Evidence = remove(f.Evidence, req.MaterialID)
			if len(f.Evidence) == 0 && f.Confirmed {
				f.Confirmed = false
				app.History = append(app.History, domain.FieldHistory{
					At: now, Round: app.CurrentRound, Actor: req.Actor,
					Field: f.Key, Action: "unconfirm",
					Before: f.Value, Note: "唯一佐证材料撤回，字段回到待确认",
					Evidence: []string{req.MaterialID},
				})
			}
			affected = true
		}

		if affected {
			app.History = append(app.History, domain.FieldHistory{
				At: now, Round: app.CurrentRound, Actor: req.Actor,
				Field: "*", Action: "withdraw", Note: req.Note,
				Evidence: []string{req.MaterialID},
			})
			app.Version++
		}
	}

	if err := s.persist(); err != nil {
		return domain.State{}, err
	}
	return deepCopy(s.state), nil
}

func appendUnique(list []string, v string) []string {
	if contains(list, v) {
		return list
	}
	return append(list, v)
}

func remove(list []string, v string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item != v {
			out = append(out, item)
		}
	}
	return out
}
