package retro

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	store *FileStore
	now   func() time.Time
}

type TargetRef struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Label string `json:"label"`
}

type EvidenceInput struct {
	Title         string   `json:"title"`
	Detail        string   `json:"detail"`
	Source        string   `json:"source"`
	SourceVersion int      `json:"sourceVersion"`
	ObservedAt    string   `json:"observedAt"`
	Supports      []string `json:"supports"`
	Contradicts   []string `json:"contradicts"`
	TimelineRefs  []string `json:"timelineRefs"`
	AffectedNodes []string `json:"affectedNodes"`
}

type EvidenceResult struct {
	State           State       `json:"state"`
	Evidence        Evidence    `json:"evidence"`
	Reopened        []TargetRef `json:"reopened"`
	Warnings        []string    `json:"warnings"`
	AffectedChanged bool        `json:"affectedChanged"`
}

type ApprovalInput struct {
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	ExpectedVersion int    `json:"expectedVersion"`
	ApprovedBy      string `json:"approvedBy"`
	Note            string `json:"note"`
}

type ReopenInput struct {
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	ExpectedVersion int    `json:"expectedVersion"`
	Reason          string `json:"reason"`
}

type ActionInput struct {
	Title        string `json:"title"`
	Detail       string `json:"detail"`
	Owner        string `json:"owner"`
	DueDate      string `json:"dueDate"`
	HypothesisID string `json:"hypothesisId"`
}

type OwnerInput struct {
	TargetKind      string `json:"targetKind"`
	TargetID        string `json:"targetId"`
	Name            string `json:"name"`
	Role            string `json:"role"`
	ExpectedVersion int    `json:"expectedVersion"`
}

type ItemUpdate struct {
	Kind            string            `json:"kind"`
	ID              string            `json:"id"`
	ExpectedVersion int               `json:"expectedVersion"`
	Fields          map[string]string `json:"fields"`
}

type EditRequest struct {
	Updates []ItemUpdate `json:"updates"`
}

type EditResult struct {
	State   State       `json:"state"`
	Updated []TargetRef `json:"updated"`
}

func NewService(store *FileStore, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{store: store, now: now}
}

func (s *Service) State() State {
	return s.store.Snapshot()
}

func (s *Service) AddEvidence(input EvidenceInput) (EvidenceResult, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Detail = strings.TrimSpace(input.Detail)
	input.Source = strings.TrimSpace(input.Source)
	input.Supports = dedupeSorted(input.Supports)
	input.Contradicts = dedupeSorted(input.Contradicts)
	input.TimelineRefs = dedupeSorted(input.TimelineRefs)
	input.AffectedNodes = dedupeSorted(input.AffectedNodes)
	if input.Title == "" || input.Source == "" {
		return EvidenceResult{}, &ValidationError{Message: "标题和来源不能为空"}
	}
	if input.SourceVersion < 1 {
		return EvidenceResult{}, &ValidationError{Message: "来源版本必须大于 0"}
	}

	var result EvidenceResult
	state, err := s.store.Mutate(func(state *State) error {
		if err := validateEvidenceRefs(state, input); err != nil {
			return err
		}
		now := s.now().UTC()
		observedAt := strings.TrimSpace(input.ObservedAt)
		if observedAt == "" {
			observedAt = now.Format(time.RFC3339)
		}
		evidence := Evidence{
			ID:            nextItemID("E", evidenceIDs(state)),
			Title:         input.Title,
			Detail:        input.Detail,
			Source:        input.Source,
			SourceVersion: input.SourceVersion,
			ObservedAt:    observedAt,
			RecordedAt:    now.Format(time.RFC3339),
			Supports:      input.Supports,
			Contradicts:   input.Contradicts,
			TimelineRefs:  input.TimelineRefs,
			AffectedNodes: input.AffectedNodes,
			Status:        EvidenceActive,
			Version:       1,
		}

		claimIndex := sourceClaimIndex(state, input.Source)
		applyClaim := false
		switch {
		case claimIndex < 0:
			state.SourceClaims = append(state.SourceClaims, SourceClaim{
				Source: input.Source, Version: input.SourceVersion,
				AffectedNodes: input.AffectedNodes, EvidenceID: evidence.ID,
				UpdatedAt: now.Format(time.RFC3339),
			})
			applyClaim = true
		case input.SourceVersion < state.SourceClaims[claimIndex].Version:
			evidence.Status = EvidenceStale
			result.Warnings = append(result.Warnings, fmt.Sprintf(
				"来源 %s 的版本 %d 早于当前版本 %d；证据已存档，但不参与影响节点重算。",
				input.Source, input.SourceVersion, state.SourceClaims[claimIndex].Version,
			))
		case input.SourceVersion == state.SourceClaims[claimIndex].Version:
			current := state.SourceClaims[claimIndex]
			if !sameStringSet(current.AffectedNodes, input.AffectedNodes) {
				return &ConflictError{Conflicts: []Conflict{{
					Kind: "source", ID: input.Source, Label: "来源版本 " + strconv.Itoa(input.SourceVersion),
					Fields: []FieldConflict{
						{Field: "affectedNodes", Submitted: input.AffectedNodes, Current: current.AffectedNodes, Reason: "同一来源版本的影响节点不一致"},
						{Field: "sourceVersion", Submitted: input.SourceVersion, Current: current.Version, Reason: "需要提升来源版本后再提交差异"},
					},
				}}}
			}
		default:
			state.SourceClaims[claimIndex] = SourceClaim{
				Source: input.Source, Version: input.SourceVersion,
				AffectedNodes: input.AffectedNodes, EvidenceID: evidence.ID,
				UpdatedAt: now.Format(time.RFC3339),
			}
			applyClaim = true
		}

		state.Evidence = append(state.Evidence, evidence)
		result.Evidence = evidence
		result.Reopened = reopenRelated(state, evidence, now)
		if applyClaim {
			recalculateAffectedNodes(state)
			result.AffectedChanged = true
		}
		return nil
	})
	if err != nil {
		return EvidenceResult{}, err
	}
	result.State = state
	return result, nil
}

func validateEvidenceRefs(state *State, input EvidenceInput) error {
	hypotheses := make(map[string]bool, len(state.Hypotheses))
	for _, item := range state.Hypotheses {
		hypotheses[item.ID] = true
	}
	timeline := make(map[string]bool, len(state.Timeline))
	for _, item := range state.Timeline {
		timeline[item.ID] = true
	}
	nodes := make(map[string]bool, len(state.Services))
	for _, item := range state.Services {
		nodes[item.ID] = true
	}
	for _, id := range append(append([]string{}, input.Supports...), input.Contradicts...) {
		if !hypotheses[id] {
			return &ValidationError{Message: "原因假设不存在: " + id}
		}
	}
	for _, id := range input.TimelineRefs {
		if !timeline[id] {
			return &ValidationError{Message: "时间线节点不存在: " + id}
		}
	}
	for _, id := range input.AffectedNodes {
		if !nodes[id] {
			return &ValidationError{Message: "服务节点不存在: " + id}
		}
	}
	return nil
}

func sourceClaimIndex(state *State, source string) int {
	for i := range state.SourceClaims {
		if state.SourceClaims[i].Source == source {
			return i
		}
	}
	return -1
}

func reopenRelated(state *State, evidence Evidence, now time.Time) []TargetRef {
	var reopened []TargetRef
	for _, id := range evidence.Supports {
		reason := "新证据 " + evidence.ID + " 支持该假设，需要重新核对结论。"
		if reopenApproved(state, "hypothesis", id, reason, evidence.ID, now) {
			reopened = append(reopened, TargetRef{Kind: "hypothesis", ID: id, Label: hypothesisLabel(state, id)})
		}
	}
	for _, id := range evidence.Contradicts {
		reason := "新证据 " + evidence.ID + " 与该假设冲突，需要重新核对结论。"
		if reopenApproved(state, "hypothesis", id, reason, evidence.ID, now) {
			reopened = append(reopened, TargetRef{Kind: "hypothesis", ID: id, Label: hypothesisLabel(state, id)})
		}
	}
	for _, id := range evidence.TimelineRefs {
		reason := "新证据 " + evidence.ID + " 关联该时间点，需要复核记录。"
		if reopenApproved(state, "timeline", id, reason, evidence.ID, now) {
			reopened = append(reopened, TargetRef{Kind: "timeline", ID: id, Label: timelineLabel(state, id)})
		}
	}
	return dedupeTargets(reopened)
}

func hypothesisLabel(state *State, id string) string {
	for _, item := range state.Hypotheses {
		if item.ID == id {
			return item.Statement
		}
	}
	return id
}

func timelineLabel(state *State, id string) string {
	for _, item := range state.Timeline {
		if item.ID == id {
			return item.Title
		}
	}
	return id
}

func dedupeTargets(targets []TargetRef) []TargetRef {
	seen := make(map[string]bool, len(targets))
	result := make([]TargetRef, 0, len(targets))
	for _, target := range targets {
		key := target.Kind + ":" + target.ID
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, target)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Kind == result[j].Kind {
			return result[i].ID < result[j].ID
		}
		return result[i].Kind < result[j].Kind
	})
	return result
}

func evidenceIDs(state *State) []string {
	ids := make([]string, 0, len(state.Evidence))
	for _, item := range state.Evidence {
		ids = append(ids, item.ID)
	}
	return ids
}

func nextItemID(prefix string, existing []string) string {
	max := 0
	for _, id := range existing {
		if !strings.HasPrefix(id, prefix) {
			continue
		}
		number, err := strconv.Atoi(strings.TrimPrefix(id, prefix))
		if err == nil && number > max {
			max = number
		}
	}
	return fmt.Sprintf("%s%d", prefix, max+1)
}

func (s *Service) Approve(input ApprovalInput) (State, error) {
	input.Kind = strings.TrimSpace(input.Kind)
	input.ID = strings.TrimSpace(input.ID)
	input.ApprovedBy = strings.TrimSpace(input.ApprovedBy)
	if input.ApprovedBy == "" {
		return State{}, &ValidationError{Message: "批准人不能为空"}
	}
	state, err := s.store.Mutate(func(state *State) error {
		item, err := findItem(state, input.Kind, input.ID)
		if err != nil {
			return err
		}
		if item.Version != input.ExpectedVersion {
			return versionConflict(item, input.ExpectedVersion)
		}
		if item.Review.Status == ReviewApproved {
			return &ConflictError{Conflicts: []Conflict{{
				Kind: item.Kind, ID: item.ID, Label: item.Label,
				Fields: []FieldConflict{{
					Field: "reviewStatus", Submitted: "approve", Current: ReviewApproved,
					Reason: "该条目已批准，请先显式重开",
				}},
			}}}
		}
		return approveExisting(state, input.Kind, input.ID, input.ApprovedBy, strings.TrimSpace(input.Note), s.now())
	})
	return state, err
}

func (s *Service) Reopen(input ReopenInput) (State, error) {
	input.Kind = strings.TrimSpace(input.Kind)
	input.ID = strings.TrimSpace(input.ID)
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Reason == "" {
		return State{}, &ValidationError{Message: "重开原因不能为空"}
	}
	state, err := s.store.Mutate(func(state *State) error {
		item, err := findItem(state, input.Kind, input.ID)
		if err != nil {
			return err
		}
		if item.Version != input.ExpectedVersion {
			return versionConflict(item, input.ExpectedVersion)
		}
		if item.Review.Status != ReviewApproved {
			return &ConflictError{Conflicts: []Conflict{{
				Kind: item.Kind, ID: item.ID, Label: item.Label,
				Fields: []FieldConflict{{
					Field: "reviewStatus", Submitted: "reopen", Current: item.Review.Status,
					Reason: "只有已批准条目需要显式重开",
				}},
			}}}
		}
		reopenApproved(state, input.Kind, input.ID, input.Reason, "", s.now())
		return nil
	})
	return state, err
}

func versionConflict(item *itemView, expected int) *ConflictError {
	fields := []FieldConflict{{
		Field: "version", Submitted: expected, Current: item.Version,
		Reason: "条目已被其他修改更新",
	}}
	keys := make([]string, 0, len(item.Snapshot))
	for key := range item.Snapshot {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		fields = append(fields, FieldConflict{
			Field: key, Submitted: "（基于旧版本提交）", Current: item.Snapshot[key],
			Reason: "并发修改",
		})
	}
	return &ConflictError{Conflicts: []Conflict{{
		Kind: item.Kind, ID: item.ID, Label: item.Label, Fields: fields,
	}}}
}

func (s *Service) ApplyEdits(request EditRequest) (EditResult, error) {
	if len(request.Updates) == 0 {
		return EditResult{}, &ValidationError{Message: "没有待保存的修改"}
	}
	seen := make(map[string]bool, len(request.Updates))
	for _, update := range request.Updates {
		key := update.Kind + ":" + update.ID
		if seen[key] {
			return EditResult{}, &ValidationError{Message: "同一批修改包含重复条目: " + key}
		}
		seen[key] = true
	}

	var result EditResult
	state, err := s.store.Mutate(func(state *State) error {
		conflicts := make([]Conflict, 0)
		for _, update := range request.Updates {
			item, err := findItem(state, update.Kind, update.ID)
			if err != nil {
				return err
			}
			if err := validateFields(state, update); err != nil {
				return err
			}
			var fields []FieldConflict
			if item.Version != update.ExpectedVersion {
				for _, name := range sortedFieldNames(update.Fields) {
					fields = append(fields, FieldConflict{
						Field: name, Submitted: update.Fields[name], Current: item.Snapshot[name],
						Reason: "条目版本已变化，逐项显示最新值",
					})
				}
				fields = append([]FieldConflict{{
					Field: "version", Submitted: update.ExpectedVersion, Current: item.Version,
					Reason: "stale_version",
				}}, fields...)
			} else if item.Review.Status == ReviewApproved {
				for _, name := range sortedFieldNames(update.Fields) {
					fields = append(fields, FieldConflict{
						Field: name, Submitted: update.Fields[name], Current: item.Snapshot[name],
						Reason: "已批准内容必须先显式重开，不能静默改写",
					})
				}
			}
			if len(fields) > 0 {
				conflicts = append(conflicts, Conflict{
					Kind: item.Kind, ID: item.ID, Label: item.Label, Fields: fields,
				})
			}
		}
		if len(conflicts) > 0 {
			return &ConflictError{Conflicts: conflicts}
		}

		for _, update := range request.Updates {
			item, _ := findItem(state, update.Kind, update.ID)
			applyFields(state, update, s.now())
			setItemVersion(state, update.Kind, update.ID, item.Version+1)
			result.Updated = append(result.Updated, TargetRef{
				Kind: item.Kind, ID: item.ID, Label: item.Label,
			})
		}
		return nil
	})
	if err != nil {
		return EditResult{}, err
	}
	result.State = state
	return result, nil
}

func sortedFieldNames(fields map[string]string) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

var editableFields = map[string]map[string]bool{
	"timeline":   {"occurredAt": true, "title": true, "detail": true},
	"hypothesis": {"statement": true, "confidence": true},
	"owner":      {"name": true, "role": true},
	"action":     {"title": true, "detail": true, "owner": true, "dueDate": true, "status": true, "hypothesisId": true},
}

func validateFields(state *State, update ItemUpdate) error {
	allowed, ok := editableFields[update.Kind]
	if !ok {
		return &ValidationError{Message: "不支持编辑的条目类型: " + update.Kind}
	}
	if len(update.Fields) == 0 {
		return &ValidationError{Message: "修改字段不能为空: " + update.ID}
	}
	for name := range update.Fields {
		if !allowed[name] {
			return &ValidationError{Message: "不能编辑字段 " + name}
		}
	}
	for _, required := range requiredFields(update.Kind) {
		submitted, present := update.Fields[required]
		if present && strings.TrimSpace(submitted) == "" {
			return &ValidationError{Message: "字段 " + required + " 不能为空"}
		}
	}
	if confidence, exists := update.Fields["confidence"]; exists {
		switch confidence {
		case "low", "medium", "high":
		default:
			return &ValidationError{Message: "置信度必须是 low、medium 或 high"}
		}
	}
	if hypothesisID := strings.TrimSpace(update.Fields["hypothesisId"]); hypothesisID != "" {
		if _, err := findItem(state, "hypothesis", hypothesisID); err != nil {
			return &ValidationError{Message: "关联的原因假设不存在: " + hypothesisID}
		}
	}
	return nil
}

func requiredFields(kind string) []string {
	switch kind {
	case "timeline":
		return []string{"occurredAt", "title"}
	case "hypothesis":
		return []string{"statement", "confidence"}
	case "owner":
		return []string{"name", "role"}
	case "action":
		return []string{"title"}
	default:
		return nil
	}
}

func applyFields(state *State, update ItemUpdate, now time.Time) {
	value := func(name string) string { return strings.TrimSpace(update.Fields[name]) }
	switch update.Kind {
	case "timeline":
		for i := range state.Timeline {
			item := &state.Timeline[i]
			if item.ID != update.ID {
				continue
			}
			if _, ok := update.Fields["occurredAt"]; ok {
				item.OccurredAt = value("occurredAt")
			}
			if _, ok := update.Fields["title"]; ok {
				item.Title = value("title")
			}
			if _, ok := update.Fields["detail"]; ok {
				item.Detail = value("detail")
			}
		}
	case "hypothesis":
		for i := range state.Hypotheses {
			item := &state.Hypotheses[i]
			if item.ID != update.ID {
				continue
			}
			if _, ok := update.Fields["statement"]; ok {
				item.Statement = value("statement")
			}
			if _, ok := update.Fields["confidence"]; ok {
				item.Confidence = value("confidence")
			}
		}
	case "owner":
		for i := range state.Owners {
			item := &state.Owners[i]
			if item.ID != update.ID {
				continue
			}
			if _, ok := update.Fields["name"]; ok {
				item.Name = value("name")
			}
			if _, ok := update.Fields["role"]; ok {
				item.Role = value("role")
			}
			item.UpdatedAt = now.UTC().Format(time.RFC3339)
		}
	case "action":
		for i := range state.Actions {
			item := &state.Actions[i]
			if item.ID != update.ID {
				continue
			}
			if _, ok := update.Fields["title"]; ok {
				item.Title = value("title")
			}
			if _, ok := update.Fields["detail"]; ok {
				item.Detail = value("detail")
			}
			if _, ok := update.Fields["owner"]; ok {
				item.Owner = value("owner")
			}
			if _, ok := update.Fields["dueDate"]; ok {
				item.DueDate = value("dueDate")
			}
			if _, ok := update.Fields["status"]; ok {
				item.Status = value("status")
			}
			if _, ok := update.Fields["hypothesisId"]; ok {
				item.HypothesisID = value("hypothesisId")
			}
		}
	}
}

func (s *Service) AddAction(input ActionInput) (ActionItem, State, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Detail = strings.TrimSpace(input.Detail)
	input.Owner = strings.TrimSpace(input.Owner)
	input.DueDate = strings.TrimSpace(input.DueDate)
	input.HypothesisID = strings.TrimSpace(input.HypothesisID)
	if input.Title == "" {
		return ActionItem{}, State{}, &ValidationError{Message: "行动项标题不能为空"}
	}
	var created ActionItem
	state, err := s.store.Mutate(func(state *State) error {
		if input.HypothesisID != "" {
			if _, err := findItem(state, "hypothesis", input.HypothesisID); err != nil {
				return &ValidationError{Message: "关联的原因假设不存在: " + input.HypothesisID}
			}
		}
		ids := make([]string, 0, len(state.Actions))
		for _, item := range state.Actions {
			ids = append(ids, item.ID)
		}
		created = ActionItem{
			ID: nextItemID("A", ids), Title: input.Title, Detail: input.Detail,
			Owner: input.Owner, DueDate: input.DueDate, Status: "待开始",
			HypothesisID: input.HypothesisID,
			CreatedAt:    s.now().UTC().Format(time.RFC3339), Version: 1,
			Review: Review{Status: ReviewDraft},
		}
		state.Actions = append(state.Actions, created)
		return nil
	})
	return created, state, err
}

func (s *Service) AssignOwner(input OwnerInput) (OwnerAssignment, State, error) {
	input.TargetKind = strings.TrimSpace(input.TargetKind)
	input.TargetID = strings.TrimSpace(input.TargetID)
	input.Name = strings.TrimSpace(input.Name)
	input.Role = strings.TrimSpace(input.Role)
	if input.TargetKind != "hypothesis" && input.TargetKind != "timeline" {
		return OwnerAssignment{}, State{}, &ValidationError{Message: "负责人目标必须是 hypothesis 或 timeline"}
	}
	if input.Name == "" || input.Role == "" {
		return OwnerAssignment{}, State{}, &ValidationError{Message: "负责人姓名和职责不能为空"}
	}
	var assigned OwnerAssignment
	state, err := s.store.Mutate(func(state *State) error {
		if _, err := findItem(state, input.TargetKind, input.TargetID); err != nil {
			return err
		}
		index := -1
		for i := range state.Owners {
			if state.Owners[i].TargetKind == input.TargetKind && state.Owners[i].TargetID == input.TargetID {
				index = i
				break
			}
		}
		if index < 0 {
			assigned = OwnerAssignment{
				ID: input.TargetID, TargetKind: input.TargetKind, TargetID: input.TargetID,
				Name: input.Name, Role: input.Role, UpdatedAt: s.now().UTC().Format(time.RFC3339),
				Version: 1, Review: Review{Status: ReviewDraft},
			}
			state.Owners = append(state.Owners, assigned)
			return nil
		}
		current := &state.Owners[index]
		if current.Version != input.ExpectedVersion {
			return versionConflict(&itemView{
				Kind: "owner", ID: current.ID, Label: current.Name + " · " + current.Role,
				Version: current.Version,
				Snapshot: map[string]string{
					"name": current.Name, "role": current.Role,
					"targetKind": current.TargetKind, "targetId": current.TargetID,
				},
			}, input.ExpectedVersion)
		}
		if current.Review.Status == ReviewApproved {
			return &ConflictError{Conflicts: []Conflict{{
				Kind: "owner", ID: current.ID, Label: current.Name + " · " + current.Role,
				Fields: []FieldConflict{
					{Field: "name", Submitted: input.Name, Current: current.Name, Reason: "已批准负责人必须先显式重开"},
					{Field: "role", Submitted: input.Role, Current: current.Role, Reason: "已批准负责人必须先显式重开"},
				},
			}}}
		}
		current.Name = input.Name
		current.Role = input.Role
		current.Version++
		current.UpdatedAt = s.now().UTC().Format(time.RFC3339)
		assigned = *current
		return nil
	})
	return assigned, state, err
}

func (s *Service) GenerateMockSummary() (MockSummary, State, error) {
	var summary MockSummary
	state, err := s.store.Mutate(func(state *State) error {
		summary = buildMockSummary(state, s.now())
		copy := summary
		state.Mock = &copy
		return nil
	})
	return summary, state, err
}

func buildMockSummary(state *State, now time.Time) MockSummary {
	conflictingEvidence := 0
	for _, evidence := range state.Evidence {
		if len(evidence.Contradicts) > 0 {
			conflictingEvidence++
		}
	}
	reopened := make([]string, 0)
	for _, item := range state.Hypotheses {
		if item.Review.Status == ReviewReopened {
			reopened = append(reopened, item.ID)
		}
	}
	for _, item := range state.Timeline {
		if item.Review.Status == ReviewReopened {
			reopened = append(reopened, item.ID)
		}
	}
	sort.Strings(reopened)

	summary := MockSummary{
		Source:      "local-mock-v1",
		GeneratedAt: now.UTC().Format(time.RFC3339),
		Summary: fmt.Sprintf(
			"当前复盘包含 %d 个时间点、%d 条原因假设和 %d 条证据；%d 条证据包含反证信息，%d 个已批准段落因新证据处于重开状态。影响重算覆盖 %d 个服务节点。",
			len(state.Timeline), len(state.Hypotheses), len(state.Evidence),
			conflictingEvidence, len(reopened), len(state.AffectedNodes),
		),
	}
	summary.Highlights = append(summary.Highlights,
		fmt.Sprintf("已保存 %d 次批准记录，批准内容以哈希快照留档。", len(state.Approvals)),
		fmt.Sprintf("当前修订号为 %d，可据此判断并发编辑是否基于最新状态。", state.Revision),
	)
	if len(reopened) > 0 {
		summary.Highlights = append(summary.Highlights,
			"重开条目: "+strings.Join(reopened, "、")+"；原批准文本未被覆盖。")
	}
	affectedLabels := make([]string, 0, len(state.AffectedNodes))
	for _, node := range state.AffectedNodes {
		affectedLabels = append(affectedLabels, node.Label)
	}
	if len(affectedLabels) > 0 {
		summary.Highlights = append(summary.Highlights,
			"受影响节点: "+strings.Join(affectedLabels, "、"))
	}

	seenTitles := make(map[string]bool)
	addSuggestion := func(action MockAction) {
		if action.Title == "" || seenTitles[action.Title] {
			return
		}
		seenTitles[action.Title] = true
		if action.SuggestedOwner == "" {
			action.SuggestedOwner = state.Incident.ReviewOwner
		}
		summary.SuggestedActions = append(summary.SuggestedActions, action)
	}
	for _, id := range reopened {
		addSuggestion(MockAction{
			Title:          "复核 " + id + " 并在新证据下重新批准",
			Detail:         "对照新增反证与原始批准快照逐字段确认，不直接覆盖历史批准文本。",
			SuggestedOwner: ownerNameForTarget(state, id),
			Priority:       "高",
			HypothesisID:   id,
		})
	}
	for _, hypothesis := range state.Hypotheses {
		if len(hypothesis.ConflictingEvidenceIDs) == 0 {
			continue
		}
		addSuggestion(MockAction{
			Title:          "为 " + hypothesis.ID + " 设计判别性检查",
			Detail:         "用可控回放或连接池排队指标区分主因与放大因素，并将结果关联到冲突证据。",
			SuggestedOwner: ownerNameForTarget(state, hypothesis.ID),
			Priority:       "中",
			HypothesisID:   hypothesis.ID,
		})
	}
	for _, action := range state.Actions {
		if action.Status == "已完成" {
			continue
		}
		addSuggestion(MockAction{
			Title:          "跟进行动项 " + action.ID + "：" + action.Title,
			Detail:         "确认负责人、截止日期和验收证据，完成后关联到复盘结论。",
			SuggestedOwner: action.Owner,
			Priority:       "中",
			HypothesisID:   action.HypothesisID,
		})
	}
	if len(summary.SuggestedActions) == 0 {
		addSuggestion(MockAction{
			Title:    "安排复盘结论复核",
			Detail:   "当前没有明显冲突，仍建议由复盘负责人确认证据覆盖度与行动项验收标准。",
			Priority: "低",
		})
	}
	if len(summary.SuggestedActions) > 6 {
		summary.SuggestedActions = summary.SuggestedActions[:6]
	}
	return summary
}

func ownerNameForTarget(state *State, targetID string) string {
	for _, owner := range state.Owners {
		if owner.TargetID == targetID {
			return owner.Name
		}
	}
	return state.Incident.ReviewOwner
}
