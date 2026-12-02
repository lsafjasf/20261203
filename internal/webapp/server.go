package webapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"rulecraft/internal/rules"
	"rulecraft/internal/store"
)

type Server struct {
	store *store.Store
}

func New(store *store.Store) *Server {
	return &Server{store: store}
}

func (server *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", server.handleHealth)
	mux.HandleFunc("GET /api/rules", server.handleRules)
	mux.HandleFunc("POST /api/rules/parse", server.handleParse)
	mux.HandleFunc("POST /api/rules/analyze", server.handleAnalyze)
	mux.HandleFunc("POST /api/rules/preview", server.handlePreview)
	mux.HandleFunc("POST /api/rules/save", server.handleSave)
	mux.HandleFunc("GET /api/rules/{id}/versions", server.handleVersions)
	mux.HandleFunc("GET /api/archive", server.handleArchive)
	mux.HandleFunc("GET /api/mock/events", server.handleMockEvents)
	mux.HandleFunc("POST /api/mock/priority", server.handleMockPriority)
}

func (server *Server) handleHealth(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"status": "ok",
		"engine": "go-standard-library",
	})
}

func (server *Server) handleRules(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"rules":   server.store.Rules(),
		"archive": archiveCounts(server.store),
	})
}

func (server *Server) handleParse(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(writer, request, &body); err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		apiError(writer, http.StatusBadRequest, "请输入自然语言规则描述")
		return
	}
	result := rules.Parse(body.Text)
	writeJSON(writer, http.StatusOK, result)
}

func (server *Server) handleAnalyze(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Rule rules.Rule `json:"rule"`
	}
	if err := decodeJSON(writer, request, &body); err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	candidate, err := normalizeRule(body.Rule, false)
	if err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, rules.Analyze(candidate, server.store.Rules()))
}

func (server *Server) handlePreview(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Rule     rules.Rule    `json:"rule"`
		EventIDs []string      `json:"eventIds"`
		Events   []rules.Event `json:"events"`
	}
	if err := decodeJSON(writer, request, &body); err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	candidate, err := normalizeRule(body.Rule, false)
	if err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	examples := selectEvents(body.EventIDs, body.Events)
	if len(examples) == 0 {
		apiError(writer, http.StatusBadRequest, "至少选择一个示例事件")
		return
	}
	response := rules.Preview(candidate, examples, server.store.Rules())
	if err := server.archivePreview(candidate, response); err != nil {
		apiError(writer, http.StatusInternalServerError, "写入命中归档失败："+err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, response)
}

func (server *Server) handleSave(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Rule     rules.Rule `json:"rule"`
		Activate bool       `json:"activate"`
		Status   string     `json:"status"`
	}
	if err := decodeJSON(writer, request, &body); err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	candidate, err := normalizeRule(body.Rule, true)
	if err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	analysis := rules.Analyze(candidate, server.store.Rules())
	if body.Activate && !analysis.CanEnable {
		writeJSON(writer, http.StatusConflict, map[string]any{
			"error":    "规则存在阻断项，暂不能启用",
			"analysis": analysis,
		})
		return
	}
	if !body.Activate {
		if body.Status == rules.StatusDraft {
			candidate.Status = rules.StatusDraft
		} else {
			candidate.Status = rules.StatusStaged
		}
	}
	saved, err := server.store.SaveRule(candidate, body.Activate)
	if err != nil {
		apiError(writer, http.StatusInternalServerError, "保存规则失败："+err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"rule":     saved,
		"analysis": analysis,
		"archive":  archiveCounts(server.store),
	})
}

func (server *Server) handleVersions(writer http.ResponseWriter, request *http.Request) {
	ruleID := request.PathValue("id")
	if ruleID == "" {
		apiError(writer, http.StatusBadRequest, "缺少规则 ID")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"ruleId":   ruleID,
		"versions": server.store.Versions(ruleID),
	})
}

func (server *Server) handleArchive(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"source":   "local-json",
		"counts":   archiveCounts(server.store),
		"hits":     server.store.Hits(30),
		"versions": server.store.Versions(""),
	})
}

func (server *Server) handleMockEvents(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"source": "local-mock",
		"events": rules.MockEvents(),
	})
}

func (server *Server) handleMockPriority(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Rule    rules.Rule `json:"rule"`
		EventID string     `json:"eventId"`
	}
	if err := decodeJSON(writer, request, &body); err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	candidate, err := normalizeRule(body.Rule, false)
	if err != nil {
		apiError(writer, http.StatusBadRequest, err.Error())
		return
	}
	examples := selectEvents([]string{body.EventID}, nil)
	if len(examples) == 0 {
		apiError(writer, http.StatusBadRequest, "未找到示例事件")
		return
	}
	response := rules.Preview(candidate, examples, server.store.Rules())
	writeJSON(writer, http.StatusOK, map[string]any{
		"source":   "local-mock",
		"eventId":  body.EventID,
		"response": response,
	})
}

func archiveCounts(store *store.Store) map[string]any {
	return map[string]any{
		"rules":    len(store.Rules()),
		"versions": len(store.Versions("")),
		"hits":     len(store.Hits(0)),
		"files":    []string{"rules.json", "versions.json", "hits.json"},
	}
}

func (server *Server) archivePreview(candidate rules.Rule, response rules.PreviewResponse) error {
	records := make([]rules.HitRecord, 0, len(response.Matches))
	candidateVersion := candidate.Version
	if stored, ok := server.store.Rule(candidate.ID); ok {
		candidateVersion = stored.Version
	}
	for _, match := range response.Matches {
		candidateMatched := false
		for _, hit := range match.Hits {
			if hit.IsCandidate && hit.Matched {
				candidateMatched = true
				break
			}
		}
		if !match.Matched || !candidateMatched {
			continue
		}
		matchedIDs := make([]string, 0, len(match.Hits))
		for _, hit := range match.Hits {
			if hit.Matched {
				matchedIDs = append(matchedIDs, hit.RuleID)
			}
		}
		priority := 0
		if match.WinningAction != nil {
			for _, hit := range match.Hits {
				if hit.Selected {
					priority = hit.Priority
					break
				}
			}
		}
		records = append(records, rules.HitRecord{
			ID: rules.NewID("hit"), At: rules.Now(), RuleID: candidate.ID,
			RuleVersion: candidateVersion, EventID: match.EventID, EventType: match.EventType,
			MatchedRuleIDs: matchedIDs, WinningRuleID: match.WinningRuleID, Priority: priority,
		})
	}
	if len(records) > 0 {
		return server.store.AddHits(records)
	}
	return nil
}

func selectEvents(eventIDs []string, supplied []rules.Event) []rules.Event {
	if len(supplied) > 0 {
		return supplied
	}
	all := rules.MockEvents()
	if len(eventIDs) == 0 {
		return all
	}
	wanted := make(map[string]bool, len(eventIDs))
	for _, id := range eventIDs {
		wanted[id] = true
	}
	result := make([]rules.Event, 0, len(eventIDs))
	for _, event := range all {
		if wanted[event.ID] {
			result = append(result, event)
		}
	}
	return result
}

func normalizeRule(candidate rules.Rule, strict bool) (rules.Rule, error) {
	candidate.ID = strings.TrimSpace(candidate.ID)
	if candidate.ID == "" {
		candidate.ID = rules.NewID("rule")
	}
	candidate.Name = strings.TrimSpace(candidate.Name)
	if candidate.Name == "" {
		candidate.Name = rules.DeriveName(candidate.Description, rules.EventLabel(candidate.Trigger.Event))
	}
	candidate.Description = strings.TrimSpace(candidate.Description)
	candidate.Trigger.Event = strings.TrimSpace(candidate.Trigger.Event)
	candidate.Trigger.EventLabel = rules.EventLabel(candidate.Trigger.Event)
	if strict && candidate.Trigger.Event == "" {
		return candidate, errors.New("触发事件不能为空")
	}
	if strict && candidate.Trigger.EventLabel == "未识别事件" {
		return candidate, errors.New("不支持的触发事件：" + candidate.Trigger.Event)
	}
	if candidate.Priority < 1 {
		candidate.Priority = 50
	}
	if candidate.Priority > 100 {
		return candidate, errors.New("优先级必须在 1 到 100 之间")
	}
	if strict && candidate.Action.Type == "" {
		return candidate, errors.New("执行动作不能为空")
	}
	if strict && candidate.Action.Target == "" {
		return candidate, errors.New("执行目标不能为空")
	}
	if candidate.Trigger.Conditions == nil {
		candidate.Trigger.Conditions = []rules.Condition{}
	}
	for index := range candidate.Trigger.Conditions {
		candidate.Trigger.Conditions[index].Field = strings.TrimSpace(candidate.Trigger.Conditions[index].Field)
		candidate.Trigger.Conditions[index].Value = strings.TrimSpace(candidate.Trigger.Conditions[index].Value)
		if candidate.Trigger.Conditions[index].Field == "" || candidate.Trigger.Conditions[index].Value == "" {
			return candidate, fmt.Errorf("第 %d 个条件缺少字段或阈值", index+1)
		}
		if candidate.Trigger.Conditions[index].Operator == "" {
			candidate.Trigger.Conditions[index].Operator = "eq"
		}
	}
	if candidate.CreatedAt == "" {
		candidate.CreatedAt = rules.Now()
	}
	candidate.UpdatedAt = rules.Now()
	return candidate, nil
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) error {
	request.Body = http.MaxBytesReader(writer, request.Body, 2<<20)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("请求 JSON 无效：%w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("请求体只能包含一个 JSON 对象")
	}
	return nil
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func apiError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}
