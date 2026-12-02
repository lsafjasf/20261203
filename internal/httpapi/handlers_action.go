package httpapi

import (
	"net/http"

	"branchd/internal/service"
)

type sendMessageRequest struct {
	Content      string `json:"content"`
	EffectTarget string `json:"effectTarget,omitempty"`
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
	req := sendMessageRequest{}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Content == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "content 不能为空"})
		return
	}
	result, err := s.service.SendMessage(
		r.PathValue("id"), req.Content,
		service.SendOptions{EffectTarget: req.EffectTarget},
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) messageDetail(w http.ResponseWriter, r *http.Request) {
	detail, err := s.service.DetailMessage(r.PathValue("messageId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) listRetrievals(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.ListRetrievals(r.PathValue("id")))
}

type mergeHTTPRequest struct {
	SourceID string `json:"sourceBranchId"`
	TargetID string `json:"targetBranchId"`
}

func (s *Server) startMerge(w http.ResponseWriter, r *http.Request) {
	req := mergeHTTPRequest{}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	preview, err := s.service.StartMerge(r.PathValue("id"), service.MergeRequest{
		SourceID: req.SourceID,
		TargetID: req.TargetID,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if len(preview.Analysis.Conflicts) > 0 {
		status = http.StatusConflict
	}
	writeJSON(w, status, preview)
}

func (s *Server) listMerges(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.ListMerges(r.PathValue("id")))
}

func (s *Server) completeMerge(w http.ResponseWriter, r *http.Request) {
	merge, err := s.service.CompleteMerge(r.PathValue("mergeId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, merge)
}

func (s *Server) listConflicts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.ListConflicts(r.PathValue("mergeId")))
}

type resolveRequest struct {
	Resolution  string `json:"resolution"`
	CustomValue string `json:"customValue,omitempty"`
}

func (s *Server) resolveConflict(w http.ResponseWriter, r *http.Request) {
	req := resolveRequest{}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	conflict, err := s.service.ResolveConflict(
		r.PathValue("conflictId"), req.Resolution, req.CustomValue)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, conflict)
}

func (s *Server) compareBranches(w http.ResponseWriter, r *http.Request) {
	sourceID := r.URL.Query().Get("source")
	targetID := r.URL.Query().Get("target")
	if sourceID == "" || targetID == "" {
		writeJSON(w, http.StatusBadRequest,
			map[string]string{"error": "需要 source 与 target 查询参数"})
		return
	}
	comparison, err := s.service.CompareBranches(sourceID, targetID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, comparison)
}

func (s *Server) exportBranch(w http.ResponseWriter, r *http.Request) {
	data, err := s.service.ExportBranch(r.PathValue("id"), r.PathValue("branchId"))
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition",
		`attachment; filename="branch-`+r.PathValue("branchId")+`.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
