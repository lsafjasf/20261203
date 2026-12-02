package service

import (
	"fmt"
	"time"

	"github.com/lsafjasf/auditserver/internal/domain"
)

// ConfirmRequest 是确认单个字段的请求。
type ConfirmRequest struct {
	ApplicationID string   `json:"applicationId"`
	Field         string   `json:"field"`
	Value         string   `json:"value"`
	Evidence      []string `json:"evidence"`
	Reviewer      string   `json:"reviewer"`
	Note          string   `json:"note"`
	Version       int      `json:"version"`
}

// DecisionRequest 是提交一轮审核结论的请求。
type DecisionRequest struct {
	ApplicationID string `json:"applicationId"`
	Decision      string `json:"decision"` // approved / rejected / need_material
	Reviewer      string `json:"reviewer"`
	Note          string `json:"note"`
	Version       int    `json:"version"`
}

var validDecisions = map[string]bool{
	"approved": true, "rejected": true, "need_material": true,
}

// ConfirmField 确认一个字段：记录结论、版本历史并递增版本号。
func (s *Service) ConfirmField(req ConfirmRequest) (domain.MergedApplication, error) {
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

	fieldIdx := -1
	for i := range app.Fields {
		if app.Fields[i].Key == req.Field {
			fieldIdx = i
			break
		}
	}
	if fieldIdx < 0 {
		return domain.MergedApplication{}, fmt.Errorf("%w: %s", ErrFieldNotFound, req.Field)
	}

	for _, mid := range req.Evidence {
		m, ok := s.state.Materials[mid]
		if !ok {
			return domain.MergedApplication{}, fmt.Errorf("材料不存在: %s", mid)
		}
		if m.Withdrawn {
			return domain.MergedApplication{}, fmt.Errorf("材料已撤回，不能作为证据: %s", mid)
		}
	}

	now := time.Now().UTC()
	before := app.Fields[fieldIdx].Value
	field := &app.Fields[fieldIdx]
	field.Value = req.Value
	field.Confirmed = true
	field.Conflicting = false // 审核确认后冲突视为已解决
	field.Evidence = cloneSlice(req.Evidence)

	app.Conclusions = append(app.Conclusions, domain.Conclusion{
		ID:       fmt.Sprintf("CON-%03d", len(app.History)+1),
		Field:    req.Field,
		Round:    app.CurrentRound,
		Reviewer: req.Reviewer,
		At:       now,
		Value:    req.Value,
		Evidence: cloneSlice(req.Evidence),
	})
	app.History = append(app.History, domain.FieldHistory{
		At: now, Round: app.CurrentRound, Actor: req.Reviewer,
		Field: req.Field, Action: "confirm",
		Before: before, After: req.Value, Note: req.Note,
		Evidence: cloneSlice(req.Evidence),
	})
	touchRound(app, req.Reviewer, req.Field)
	app.Version++

	if err := s.persist(); err != nil {
		return domain.MergedApplication{}, err
	}
	return deepCopyApp(*app), nil
}

// SubmitDecision 结束当前轮次；need_material 时自动开启下一轮，实现多轮审核。
func (s *Service) SubmitDecision(req DecisionRequest) (domain.MergedApplication, error) {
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
	if !validDecisions[req.Decision] {
		return domain.MergedApplication{}, fmt.Errorf("非法决策: %s", req.Decision)
	}

	now := time.Now().UTC()
	roundIdx := -1
	for i := range app.Rounds {
		if app.Rounds[i].Round == app.CurrentRound {
			roundIdx = i
			break
		}
	}
	round := &app.Rounds[roundIdx]
	round.Reviewer = req.Reviewer
	round.FinishedAt = now
	round.Decision = req.Decision
	round.Note = req.Note

	app.History = append(app.History, domain.FieldHistory{
		At: now, Round: app.CurrentRound, Actor: req.Reviewer,
		Field: "*", Action: "round_decision", After: req.Decision, Note: req.Note,
	})

	switch req.Decision {
	case "approved", "rejected":
		app.Status = req.Decision
	case "need_material":
		app.Status = "awaiting_material"
		next := app.CurrentRound + 1
		app.Rounds = append(app.Rounds, domain.ReviewRound{
			Round: next, StartedAt: now, Decision: "pending",
		})
		app.CurrentRound = next
	}
	app.Version++

	if err := s.persist(); err != nil {
		return domain.MergedApplication{}, err
	}
	return deepCopyApp(*app), nil
}

func touchRound(app *domain.MergedApplication, reviewer, field string) {
	for i := range app.Rounds {
		if app.Rounds[i].Round == app.CurrentRound {
			app.Rounds[i].Reviewer = reviewer
			if !contains(app.Rounds[i].UpdatedFields, field) {
				app.Rounds[i].UpdatedFields = append(app.Rounds[i].UpdatedFields, field)
			}
			return
		}
	}
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
