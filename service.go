package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type previewGrant struct {
	Hash           string
	SourceRevision int
	FieldVersions  map[string]int
	ExpiresAt      time.Time
}

type App struct {
	store          *Store
	mu             sync.Mutex
	dataMu         sync.Mutex
	inflight       map[string]string
	previews       map[string]previewGrant
	executionDelay time.Duration
}

type ExecuteRequest struct {
	FilterID     string    `json:"filterId,omitempty"`
	Title        string    `json:"title,omitempty"`
	Query        string    `json:"query,omitempty"`
	Tree         *TreeNode `json:"tree,omitempty"`
	PreviewToken string    `json:"previewToken,omitempty"`
}

type ConfirmResult struct {
	Task         ExecutionTask `json:"task"`
	Filter       SavedFilter   `json:"filter"`
	Deduplicated bool          `json:"deduplicated"`
}

type AppError struct {
	Status  int
	Code    string
	Message string
}

func (e *AppError) Error() string { return e.Message }

func NewApp(store *Store) *App {
	return &App{
		store: store, inflight: map[string]string{}, previews: map[string]previewGrant{},
		executionDelay: 260 * time.Millisecond,
	}
}

func (a *App) Interpret(query string) InterpretResponse {
	if query == "" {
		query = "高价值客户，SaaS 或 金融行业"
	}
	parsed := mockInterpret(query)
	preview := a.Preview(parsed.Tree)
	return InterpretResponse{
		Query: query, Title: parsed.Title, Tree: preview.Tree, Estimate: preview.Estimate,
		Issues: preview.Issues, Ambiguities: parsed.Ambiguities, MockProvider: "local-mock-v1",
		Interpretation: parsed.Summary, PreviewToken: preview.PreviewToken, ExpiresAt: preview.ExpiresAt,
	}
}

func (a *App) Preview(tree *TreeNode) PreviewResponse {
	records, state := a.store.Data()
	tree = cloneTree(tree)
	issues, _ := validateTree(tree, state)
	if len(issues) > 0 {
		return PreviewResponse{
			Valid: false, Tree: tree, Issues: issues,
			Estimate: makeEstimate(len(records), 0, nil, state.SourceRevision),
		}
	}
	ids, stats, err := evaluateTree(tree, records)
	if err != nil {
		return PreviewResponse{
			Valid: false, Tree: tree, Issues: []ValidationIssue{
				issue("", "", "evaluation_failed", err.Error()),
			},
			Estimate: makeEstimate(len(records), 0, nil, state.SourceRevision),
		}
	}
	token := randomID("preview")
	expires := time.Now().UTC().Add(15 * time.Minute)
	a.mu.Lock()
	a.previews[token] = previewGrant{
		Hash: conditionHash(tree), SourceRevision: state.SourceRevision,
		FieldVersions: cloneMap(state.FieldVersions), ExpiresAt: expires,
	}
	a.cleanupPreviewsLocked()
	a.mu.Unlock()
	return PreviewResponse{
		Valid: true, Tree: tree, Issues: []ValidationIssue{},
		Estimate:     makeEstimate(len(records), len(ids), stats, state.SourceRevision),
		PreviewToken: token, ExpiresAt: expires,
	}
}

func (a *App) Confirm(req ExecuteRequest) (ConfirmResult, error) {
	if req.FilterID != "" {
		filter, ok := a.store.GetFilter(req.FilterID)
		if !ok {
			return ConfirmResult{}, &AppError{Status: 404, Code: "filter_not_found", Message: "筛选不存在"}
		}
		return a.launch(filter)
	}

	if req.Tree == nil {
		return ConfirmResult{}, &AppError{Status: 400, Code: "tree_required", Message: "缺少条件树"}
	}
	hash := conditionHash(req.Tree)
	grant, ok := a.previewGrant(req.PreviewToken)
	if !ok {
		return ConfirmResult{}, &AppError{
			Status: 428, Code: "preview_required",
			Message: "请先预览可编辑条件树和预计范围，再确认执行",
		}
	}
	records, state := a.store.Data()
	if grant.Hash != hash {
		return ConfirmResult{}, &AppError{
			Status: 409, Code: "preview_mismatch", Message: "条件在预览后发生变化，请重新预览",
		}
	}
	if grant.SourceRevision != state.SourceRevision || !sameVersions(grant.FieldVersions, state.FieldVersions) {
		return ConfirmResult{}, &AppError{
			Status: 409, Code: "source_version_changed",
			Message: "资料版本在预览后已更新，请重新预览预计范围",
		}
	}
	tree := cloneTree(req.Tree)
	issues, _ := validateTree(tree, state)
	if len(issues) > 0 {
		return ConfirmResult{}, &AppError{
			Status: 422, Code: "invalid_condition_tree", Message: issues[0].Message,
		}
	}
	ids, stats, err := evaluateTree(tree, records)
	if err != nil {
		return ConfirmResult{}, &AppError{Status: 422, Code: "evaluation_failed", Message: err.Error()}
	}
	now := time.Now().UTC()
	filter := SavedFilter{
		ID: randomID("filter"), OwnerID: viewer.ID, Title: defaultTitle(req.Title, req.Query),
		Query: req.Query, Tree: tree, ConditionHash: hash, Status: statusReady,
		Estimate:  makeEstimate(len(records), len(ids), stats, state.SourceRevision),
		CreatedAt: now, UpdatedAt: now,
	}
	return a.launch(filter)
}

func (a *App) launch(filter SavedFilter) (ConfirmResult, error) {
	key := filter.OwnerID + "|" + filter.ConditionHash
	a.mu.Lock()
	if taskID, exists := a.inflight[key]; exists {
		a.mu.Unlock()
		task, ok := a.store.GetTask(taskID)
		if ok {
			existing, found := a.store.GetFilter(task.FilterID)
			if found {
				return ConfirmResult{Task: task, Filter: existing, Deduplicated: true}, nil
			}
		}
		a.mu.Lock()
		delete(a.inflight, key)
		a.mu.Unlock()
		return ConfirmResult{}, &AppError{
			Status: 409, Code: "duplicate_task_conflict", Message: "相同条件正在执行，请稍后重试",
		}
	}

	taskID := randomID("task")
	now := time.Now().UTC()
	task := ExecutionTask{
		ID: taskID, FilterID: filter.ID, OwnerID: filter.OwnerID,
		ConditionHash: filter.ConditionHash, Status: "queued", Stage: "queued",
		Progress: 5, Message: "任务已创建，等待执行", CreatedAt: now, UpdatedAt: now,
	}
	filter.LatestExecutionID = taskID
	filter.RunCount++
	filter.Status = statusRunning
	filter.UpdatedAt = now

	a.inflight[key] = taskID
	if err := a.store.UpsertFilter(filter); err != nil {
		delete(a.inflight, key)
		a.mu.Unlock()
		return ConfirmResult{}, &AppError{Status: 500, Code: "persist_failed", Message: err.Error()}
	}
	if err := a.store.UpsertTask(task); err != nil {
		delete(a.inflight, key)
		a.mu.Unlock()
		return ConfirmResult{}, &AppError{Status: 500, Code: "persist_failed", Message: err.Error()}
	}
	a.mu.Unlock()

	go a.runTask(taskID, key)
	return ConfirmResult{Task: task, Filter: filter, Deduplicated: false}, nil
}

func (a *App) previewGrant(token string) (previewGrant, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	grant, ok := a.previews[token]
	if !ok || time.Now().UTC().After(grant.ExpiresAt) {
		delete(a.previews, token)
		return previewGrant{}, false
	}
	grant.FieldVersions = cloneMap(grant.FieldVersions)
	return grant, true
}

func (a *App) cleanupPreviewsLocked() {
	now := time.Now().UTC()
	for token, grant := range a.previews {
		if now.After(grant.ExpiresAt) {
			delete(a.previews, token)
		}
	}
}

func sameVersions(left, right map[string]int) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func defaultTitle(title, query string) string {
	if title != "" {
		return title
	}
	if query != "" {
		return makeTitle(query, nil)
	}
	return "未命名筛选"
}

func randomID(prefix string) string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(buffer)
}
