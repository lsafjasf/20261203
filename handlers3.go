package main

import (
	"fmt"
	"net/http"
)

// generate 生成前先逐字段校验，再生成文档；人工修订保留。
func (srv *server) generate(w http.ResponseWriter, r *http.Request) {
	s := srv.store
	var doc Doc
	var invalid map[string][]FieldError
	err := s.locked(func() error {
		rt := s.routeByID(r.PathValue("id"))
		if rt == nil {
			return errNotFound
		}
		schema := s.schemaByVersion(rt.SchemaVersion)
		if schema == nil {
			return fmt.Errorf("schema v%d 不存在", rt.SchemaVersion)
		}
		invalid = map[string][]FieldError{}
		for i := range s.Examples {
			ex := &s.Examples[i]
			if ex.RouteID != rt.ID || ex.Stale {
				continue
			}
			if errs := validateExample(ex, schema); len(errs) > 0 {
				ex.Valid = false
				ex.InvalidReason = errs[0].Field + ": " + errs[0].Message
				invalid[ex.ID] = errs
			}
		}
		takeSnapshot(s, rt.ID, "重新生成前自动快照")
		doc = generateDoc(s, rt, schema)
		upsertDoc(s, doc)
		return nil
	})
	if err == errNotFound {
		writeErr(w, http.StatusNotFound, "路由不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"doc": doc, "invalidExamples": invalid})
}

// rollback 恢复指定快照当时的文档版本。
func (srv *server) rollback(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SnapshotID string `json:"snapshotId"`
	}
	if !decode(w, r, &in) {
		return
	}
	s := srv.store
	var restored Doc
	err := s.locked(func() error {
		rt := s.routeByID(r.PathValue("id"))
		if rt == nil {
			return errNotFound
		}
		var snap *Snapshot
		for i := range s.Snapshots {
			if s.Snapshots[i].ID == in.SnapshotID && s.Snapshots[i].RouteID == rt.ID {
				snap = &s.Snapshots[i]
			}
		}
		if snap == nil {
			return fmt.Errorf("快照 %s 不存在", in.SnapshotID)
		}
		takeSnapshot(s, rt.ID, "回滚前自动快照")
		restored = snap.Doc
		restored.GeneratedAt = nowISO()
		upsertDoc(s, restored)
		rt.SchemaVersion = snap.Doc.SchemaVersion
		return nil
	})
	if err == errNotFound {
		writeErr(w, http.StatusNotFound, "路由不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, restored)
}

func (srv *server) snapshots(w http.ResponseWriter, r *http.Request) {
	s := srv.store
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Snapshot
	for _, snap := range s.Snapshots {
		if snap.RouteID == r.PathValue("id") {
			out = append(out, snap)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (srv *server) callers(w http.ResponseWriter, r *http.Request) {
	s := srv.store
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, s.Callers)
}

func (srv *server) createCaller(w http.ResponseWriter, r *http.Request) {
	var in Caller
	if !decode(w, r, &in) {
		return
	}
	if in.Name == "" {
		writeErr(w, http.StatusBadRequest, "调用方名称不能为空")
		return
	}
	s := srv.store
	_ = s.locked(func() error {
		in.ID = fmt.Sprintf("caller-%d", len(s.Callers)+1)
		s.Callers = append(s.Callers, in)
		return nil
	})
	writeJSON(w, http.StatusCreated, in)
}

// putOverride 登记人工修订，全量重生成时优先保留。
func (srv *server) putOverride(w http.ResponseWriter, r *http.Request) {
	var in Override
	if !decode(w, r, &in) {
		return
	}
	if in.RouteID == "" || in.FieldName == "" {
		writeErr(w, http.StatusBadRequest, "routeId 与 fieldName 不能为空")
		return
	}
	s := srv.store
	err := s.locked(func() error {
		if s.routeByID(in.RouteID) == nil {
			return errNotFound
		}
		in.UpdatedAt = nowISO()
		for i := range s.Overrides {
			if s.Overrides[i].RouteID == in.RouteID && s.Overrides[i].FieldName == in.FieldName {
				s.Overrides[i] = in
				return nil
			}
		}
		s.Overrides = append(s.Overrides, in)
		return nil
	})
	if err == errNotFound {
		writeErr(w, http.StatusNotFound, "路由不存在")
		return
	}
	writeJSON(w, http.StatusOK, in)
}
