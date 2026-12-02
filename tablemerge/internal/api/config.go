package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"tablemerge/internal/join"
	"tablemerge/internal/model"
	"tablemerge/internal/store"
)

type createConfigReq struct {
	LeftKeys  []string `json:"leftKeys"`
	RightKeys []string `json:"rightKeys"`
	JoinType  string   `json:"joinType"`
}

func validJoinType(jt string) bool {
	switch jt {
	case "inner", "left", "right", "full":
		return true
	}
	return false
}

func configID(left, right string, lk, rk []string, jt string) string {
	raw, _ := json.Marshal([]any{left, right, lk, rk, jt})
	sum := sha256.Sum256(raw)
	return "cfg-" + hex.EncodeToString(sum[:10])
}

func (s *Server) handleCreateConfig(w http.ResponseWriter, r *http.Request) {
	var req createConfigReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	left, right := s.store.Left(), s.store.Right()
	if err := validateKeys(left, right, req.LeftKeys, req.RightKeys); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !validJoinType(req.JoinType) {
		writeErr(w, http.StatusBadRequest, "joinType must be one of inner, left, right, full")
		return
	}

	id := configID(left.Name, right.Name, req.LeftKeys, req.RightKeys, req.JoinType)
	cfg := model.JoinConfig{
		ID: id, LeftName: left.Name, RightName: right.Name,
		LeftKeys: req.LeftKeys, RightKeys: req.RightKeys, JoinType: req.JoinType,
		Mappings:  join.DefaultMappings(left, right),
		UpdatedAt: time.Now().UTC(),
	}
	if existing, err := s.store.GetConfig(id); err == nil {
		writeJSON(w, http.StatusOK, existing) // deterministic id: return existing
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.SaveConfig(cfg); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, cfg)
}

func (s *Server) handleListConfigs(w http.ResponseWriter, r *http.Request) {
	configs, err := s.store.LoadConfigs()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, configs)
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetConfig(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

type updateConfigReq struct {
	LeftKeys  []string             `json:"leftKeys,omitempty"`
	RightKeys []string             `json:"rightKeys,omitempty"`
	JoinType  string               `json:"joinType,omitempty"`
	Mappings  []model.FieldMapping `json:"mappings,omitempty"`
}

// handleUpdateConfig recomputes the preview after a key change while
// preserving confirmed mappings/transforms, and stores the config.
func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetConfig(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var req updateConfigReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	left, right := s.store.Left(), s.store.Right()

	keyChanged := len(req.LeftKeys) > 0 || len(req.RightKeys) > 0
	if keyChanged {
		lk, rk := req.LeftKeys, req.RightKeys
		if len(lk) == 0 {
			lk = cfg.LeftKeys
		}
		if len(rk) == 0 {
			rk = cfg.RightKeys
		}
		if err := validateKeys(left, right, lk, rk); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		cfg.LeftKeys, cfg.RightKeys = lk, rk
		// Recompute suggestions but keep confirmed transforms untouched.
		cfg.Mappings = join.RecomputeMappings(left, right, cfg.Mappings)
	}
	if req.JoinType != "" {
		if !validJoinType(req.JoinType) {
			writeErr(w, http.StatusBadRequest, "joinType must be one of inner, left, right, full")
			return
		}
		cfg.JoinType = req.JoinType
	}
	if len(req.Mappings) > 0 {
		cfg.Mappings = mergeConfirmedMappings(cfg.Mappings, req.Mappings)
	}
	cfg.UpdatedAt = time.Now().UTC()
	if err := s.store.SaveConfig(*cfg); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	preview := s.buildPreview(cfg)
	writeJSON(w, http.StatusOK, preview)
}

// mergeConfirmedMappings applies client edits while never letting a
// recomputed suggestion overwrite an already confirmed transform.
func mergeConfirmedMappings(stored, edits []model.FieldMapping) []model.FieldMapping {
	editsByAlias := map[string]model.FieldMapping{}
	for _, m := range edits {
		editsByAlias[m.OutputAlias] = m
	}
	out := make([]model.FieldMapping, len(stored))
	for i, m := range stored {
		edit, ok := editsByAlias[m.OutputAlias]
		if !ok {
			out[i] = m
			continue
		}
		merged := m
		merged.Enabled = edit.Enabled
		if edit.Transform.Kind != "" {
			if m.Confirmed && edit.Transform.Kind != m.Transform.Kind {
				// confirmed transform is protected: ignore attempted overwrite
			} else {
				merged.Transform = edit.Transform
			}
		}
		merged.Confirmed = edit.Confirmed || m.Confirmed
		out[i] = merged
	}
	return out
}
