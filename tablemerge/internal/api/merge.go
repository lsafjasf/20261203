package api

import (
	"errors"
	"net/http"

	"tablemerge/internal/join"
	"tablemerge/internal/model"
	"tablemerge/internal/store"
)

func (s *Server) buildPreview(cfg *model.JoinConfig) model.PreviewResult {
	left, right := s.store.Left(), s.store.Right()
	engine := join.Execute(left, right, cfg.LeftKeys, cfg.RightKeys, cfg.JoinType, cfg.Mappings)
	sug := join.Analyze(left, right, cfg.LeftKeys, cfg.RightKeys)
	var risk *model.JoinRisk
	for i := range sug.Risks {
		if sug.Risks[i].JoinType == cfg.JoinType {
			risk = &sug.Risks[i]
		}
	}
	risks := []model.JoinRisk{}
	if risk != nil {
		risks = append(risks, *risk)
	}
	return model.PreviewResult{
		ConfigID: cfg.ID, JoinType: cfg.JoinType,
		OutputColumns: engine.Columns, Rows: engine.Rows,
		TotalOutputRows:  len(engine.Rows),
		LostLeftRows:     engine.LostLeftRows,
		LostRightRows:    engine.LostRightRows,
		DuplicateGroups:  engine.DuplicateGroups,
		OverriddenFields: engine.OverriddenFields,
		Risks:            risks, Mappings: cfg.Mappings,
		StructurallyLocked: cfg.Lock != nil,
	}
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetConfig(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.buildPreview(cfg))
}

func (s *Server) handleLock(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetConfig(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.LockConfig(cfg); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, _ := s.store.GetConfig(cfg.ID)
	writeJSON(w, http.StatusOK, updated.Lock)
}

func (s *Server) handleMerge(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.GetConfig(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.VerifyLock(cfg); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	preview := s.buildPreview(cfg)
	rb, err := s.store.CommitMerge(cfg, preview.OutputColumns, preview.Rows)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"preview": preview, "rollbackPoint": rb,
	})
}

func (s *Server) handleMerged(w http.ResponseWriter, r *http.Request) {
	state, err := s.store.LoadMerge()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if state == nil {
		writeJSON(w, http.StatusOK, model.MergeState{})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	rb, err := s.store.Rollback()
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rolledBackTo": rb})
}

func (s *Server) handleDrift(w http.ResponseWriter, r *http.Request) {
	t, ok := s.store.DriftSchema(r.PathValue("table"))
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown table")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"table": t.Name, "schemaVersion": t.SchemaVer,
	})
}
