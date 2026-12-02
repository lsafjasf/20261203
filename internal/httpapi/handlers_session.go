package httpapi

import (
	"net/http"

	"branchd/internal/domain"
	"branchd/internal/service"
)

func (s *Server) listSessions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.service.ListSessions())
}

type createSessionRequest struct {
	Title  string              `json:"title"`
	Config *domain.ModelConfig `json:"config,omitempty"`
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	req := createSessionRequest{}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	config := domain.ModelConfig{}
	if req.Config != nil {
		config = *req.Config
	}
	session, branch, err := s.service.CreateSession(req.Title, config)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"session": session,
		"branch":  branch,
	})
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	session, err := s.service.GetSession(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (s *Server) updateConfig(w http.ResponseWriter, r *http.Request) {
	config := domain.ModelConfig{}
	if err := decodeJSON(r, &config); err != nil {
		writeError(w, err)
		return
	}
	version, err := s.service.UpdateSessionConfig(r.PathValue("id"), config)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId":     r.PathValue("id"),
		"configVersion": version,
		"note":          "历史分支配置不可变；仅之后的分叉可选择新配置",
	})
}

func (s *Server) sessionGraph(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.GraphView(r.PathValue("id")))
}

func (s *Server) listBranches(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.ListBranches(r.PathValue("id")))
}

type forkRequest struct {
	Name      string              `json:"name"`
	MessageID string              `json:"messageId"`
	Config    *domain.ModelConfig `json:"config,omitempty"`
	UseLatest bool                `json:"useLatest"`
	Color     string              `json:"color"`
}

func (s *Server) forkBranch(w http.ResponseWriter, r *http.Request) {
	req := forkRequest{}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	branch, err := s.service.ForkBranch(r.PathValue("id"), service.ForkRequest{
		Name:      req.Name,
		MessageID: req.MessageID,
		Config:    req.Config,
		UseLatest: req.UseLatest,
		Color:     req.Color,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, branch)
}

func (s *Server) switchBranch(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.SwitchBranch(r.PathValue("id"), r.PathValue("branchId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) branchMessages(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK,
		s.service.VisibleMessages(r.PathValue("id"), r.PathValue("branchId")))
}
