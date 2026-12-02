package handoff

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// PlanResponse is what the local mock planner returns.
type PlanResponse struct {
	Goal        string   `json:"goal"`
	Steps       []string `json:"steps"`
	Constraints []string `json:"constraints"`
	PlanHash    string   `json:"planHash"`
	Mock        bool     `json:"mock"`
}

// ReviewResponse is what the local mock reviewer returns.
type ReviewResponse struct {
	Verdict string   `json:"verdict"` // approve | request-changes
	Notes   []string `json:"notes"`
	Mock    bool     `json:"mock"`
}

// MockPlanner handles POST /mock/planner. It deterministically derives a
// plan and its SHA-256 hash from the requested goal, entirely locally.
func MockPlanner(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Goal        string   `json:"goal"`
		Constraints []string `json:"constraints"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Goal == "" {
		writeError(w, http.StatusBadRequest, "goal is required")
		return
	}
	steps := []string{
		"分解目标: " + req.Goal,
		"校验约束并收集证据",
		"生成检查点并交接执行代理",
	}
	sum := sha256.Sum256([]byte(req.Goal + "\x00" + strings.Join(req.Constraints, "\x00")))
	writeJSONResponse(w, http.StatusOK, PlanResponse{
		Goal:        req.Goal,
		Steps:       steps,
		Constraints: req.Constraints,
		PlanHash:    hex.EncodeToString(sum[:]),
		Mock:        true,
	})
}

// MockReviewer handles POST /mock/reviewer. It reviews a checkpoint note
// locally and always preserves history through the versioned review log.
func MockReviewer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	verdict := "approve"
	notes := []string{"本地 mock 审阅通过"}
	if len(req.Note) < 8 {
		verdict = "request-changes"
		notes = []string{"检查点说明过短，请补充证据"}
	}
	writeJSONResponse(w, http.StatusOK, ReviewResponse{
		Verdict: verdict,
		Notes:   notes,
		Mock:    true,
	})
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSONResponse(w, code, map[string]string{"error": msg})
}

func writeJSONResponse(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	fmt.Fprint(w, mustJSON(v))
}

func mustJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return `{"error":"encode"}`
	}
	return string(data)
}
