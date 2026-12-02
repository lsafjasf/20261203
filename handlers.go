package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const sampleLimit = 200

type Server struct {
	store *Store
	mux   *http.ServeMux
}

func NewServer(store *Store, staticHandler http.Handler) *Server {
	s := &Server{store: store, mux: http.NewServeMux()}
	s.routes(staticHandler)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes(staticHandler http.Handler) {
	s.mux.HandleFunc("POST /api/datasets", s.createDataset)
	s.mux.HandleFunc("GET /api/datasets", s.listDatasets)
	s.mux.HandleFunc("GET /api/datasets/{id}", s.getDataset)
	s.mux.HandleFunc("PUT /api/datasets/{id}/fields/{name}", s.updateField)
	s.mux.HandleFunc("POST /api/datasets/{id}/reinfer", s.reinfer)
	s.mux.HandleFunc("POST /api/datasets/{id}/mappings", s.applyMapping)
	s.mux.HandleFunc("GET /api/datasets/{id}/mappings", s.listMappings)
	s.mux.HandleFunc("POST /api/datasets/{id}/mappings/{mid}/rollback", s.rollbackMapping)
	s.mux.HandleFunc("GET /api/assets", s.listAssets)
	s.mux.HandleFunc("POST /api/assets", s.createAsset)
	s.mux.Handle("/", staticHandler)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// createDataset 接收 CSV 原文（?name=xxx），解析并自动推断字段。
func (s *Server) createDataset(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		writeErr(w, 400, "读取请求体失败")
		return
	}
	rd := csv.NewReader(strings.NewReader(string(body)))
	rd.FieldsPerRecord = -1
	rd.TrimLeadingSpace = true
	records, err := rd.ReadAll()
	if err != nil || len(records) == 0 {
		writeErr(w, 400, "CSV 解析失败或内容为空")
		return
	}
	header := records[0]
	samples := records[1:]
	if len(samples) > sampleLimit {
		samples = samples[:sampleLimit]
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "dataset"
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	ds := &Dataset{
		ID:        s.store.nextID("ds"),
		Name:      name,
		Header:    header,
		Samples:   samples,
		Fields:    InferDataset(header, samples),
		Version:   1,
		CreatedAt: time.Now(),
	}
	s.store.snapshotLocked(ds)
	s.store.Datasets[ds.ID] = ds
	if err := s.store.save(); err != nil {
		writeErr(w, 500, "保存失败: "+err.Error())
		return
	}
	writeJSON(w, 201, ds)
}

func (s *Server) listDatasets(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	out := make([]*Dataset, 0, len(s.store.Datasets))
	for _, d := range s.store.Datasets {
		out = append(out, d)
	}
	writeJSON(w, 200, out)
}

func (s *Server) getDataset(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	ds, ok := s.store.Datasets[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "数据集不存在")
		return
	}
	writeJSON(w, 200, ds)
}

// updateField 人工编辑字段说明；确认后锁定，自动推断不得覆盖。
func (s *Server) updateField(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Type         *string `json:"type"`
		Unit         *string `json:"unit"`
		Sensitivity  *string `json:"sensitivity"`
		Description  *string `json:"description"`
		IsPrimaryKey *bool   `json:"isPrimaryKey"`
		Lock         *bool   `json:"lock"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "请求体不是合法 JSON")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	ds, ok := s.store.Datasets[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "数据集不存在")
		return
	}
	var target *Field
	for i := range ds.Fields {
		if ds.Fields[i].Name == r.PathValue("name") {
			target = &ds.Fields[i]
			break
		}
	}
	if target == nil {
		writeErr(w, 404, "字段不存在")
		return
	}
	if req.Type != nil {
		target.Type = *req.Type
	}
	if req.Unit != nil {
		target.Unit = *req.Unit
	}
	if req.Sensitivity != nil {
		target.Sensitivity = *req.Sensitivity
	}
	if req.Description != nil {
		target.Description = *req.Description
	}
	if req.IsPrimaryKey != nil {
		target.IsPrimaryKey = *req.IsPrimaryKey
	}
	// 人工说明即人工确认：来源置为 manual 并锁定（除非显式解锁）
	target.Source = "manual"
	target.Locked = true
	target.LowConfidence = false
	target.Confidence = 1
	if req.Lock != nil {
		target.Locked = *req.Lock
	}
	if err := s.store.save(); err != nil {
		writeErr(w, 500, "保存失败: "+err.Error())
		return
	}
	writeJSON(w, 200, target)
}

// reinfer 批量重跑推断：只更新未锁定字段，人工确认结果不被覆盖。
func (s *Server) reinfer(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	ds, ok := s.store.Datasets[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "数据集不存在")
		return
	}
	fresh := InferDataset(ds.Header, ds.Samples)
	freshByName := map[string]Field{}
	for _, f := range fresh {
		freshByName[f.Name] = f
	}
	updated, skipped := 0, 0
	for i := range ds.Fields {
		f := &ds.Fields[i]
		if f.Locked || f.Source == "manual" {
			skipped++
			continue
		}
		if nf, ok := freshByName[f.Name]; ok {
			nf.Description = f.Description // 保留已有说明
			ds.Fields[i] = nf
			updated++
		}
	}
	if err := s.store.save(); err != nil {
		writeErr(w, 500, "保存失败: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"updated": updated, "skipped": skipped, "fields": ds.Fields,
	})
}

var validTypes = map[string]bool{
	"string": true, "int": true, "float": true, "bool": true, "date": true,
}

// validateChange 校验单个变更：字段存在、新名不冲突、类型可迁移。
func validateChange(ds *Dataset, c FieldChange) error {
	var target *Field
	for i := range ds.Fields {
		if ds.Fields[i].Name == c.Field {
			target = &ds.Fields[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("字段 %q 不存在", c.Field)
	}
	if c.NewName != "" && c.NewName != c.Field {
		for _, f := range ds.Fields {
			if f.Name == c.NewName {
				return fmt.Errorf("新名称 %q 与现有字段冲突", c.NewName)
			}
		}
	}
	if c.NewType != "" {
		if !validTypes[c.NewType] {
			return fmt.Errorf("不支持的类型 %q", c.NewType)
		}
		if !typeMigratable(ds, c.Field, c.NewType) {
			return fmt.Errorf("字段 %q 的样例值无法迁移为 %s", c.Field, c.NewType)
		}
	}
	return nil
}

// typeMigratable 用样例值验证类型迁移可行性。
func typeMigratable(ds *Dataset, field, newType string) bool {
	idx := -1
	for i, h := range ds.Header {
		if h == field {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	var col []string
	for _, row := range ds.Samples {
		if idx < len(row) {
			col = append(col, row[idx])
		}
	}
	inferred, conf := inferType(col)
	if newType == "string" {
		return true
	}
	return inferred == newType && conf >= 1
}

// applyMapping 应用重命名/类型迁移，生成新版本映射并找出受影响资产。
func (s *Server) applyMapping(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Changes []FieldChange `json:"changes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Changes) == 0 {
		writeErr(w, 400, "请求体需包含非空 changes 数组")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	ds, ok := s.store.Datasets[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "数据集不存在")
		return
	}
	m := &Mapping{
		ID:          s.store.nextID("mp"),
		DatasetID:   ds.ID,
		FromVersion: ds.Version,
		Changes:     req.Changes,
		CreatedAt:   time.Now(),
	}
	// 先全量校验，任一失败则记录 failed 映射且不改动数据
	for _, c := range req.Changes {
		if err := validateChange(ds, c); err != nil {
			m.Status = "failed"
			m.Error = err.Error()
			m.ToVersion = ds.Version
			s.store.Mappings[m.ID] = m
			s.store.save()
			writeJSON(w, 422, m)
			return
		}
	}
	// 受影响资产：按变更前字段名匹配
	var oldNames []string
	for _, c := range req.Changes {
		oldNames = append(oldNames, c.Field)
	}
	m.AffectedAssets = s.store.affectedAssetsLocked(ds.ID, oldNames...)

	s.store.snapshotLocked(ds) // 回退点
	for _, c := range req.Changes {
		for i := range ds.Fields {
			if ds.Fields[i].Name != c.Field {
				continue
			}
			if c.NewName != "" {
				ds.Fields[i].Name = c.NewName
			}
			if c.NewType != "" {
				ds.Fields[i].Type = c.NewType
			}
		}
		for j, h := range ds.Header {
			if h == c.Field && c.NewName != "" {
				ds.Header[j] = c.NewName
			}
		}
		// 同步资产引用，保持资产可用
		if c.NewName != "" {
			for _, a := range s.store.Assets {
				if a.DatasetID != ds.ID {
					continue
				}
				for k, f := range a.Fields {
					if f == c.Field {
						a.Fields[k] = c.NewName
					}
				}
			}
		}
	}
	ds.Version++
	m.ToVersion = ds.Version
	m.Status = "applied"
	s.store.snapshotLocked(ds)
	s.store.Mappings[m.ID] = m
	if err := s.store.save(); err != nil {
		writeErr(w, 500, "保存失败: "+err.Error())
		return
	}
	writeJSON(w, 201, m)
}

func (s *Server) listMappings(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	out := []*Mapping{}
	for _, m := range s.store.Mappings {
		if m.DatasetID == r.PathValue("id") {
			out = append(out, m)
		}
	}
	writeJSON(w, 200, out)
}

// rollbackMapping 回退一次已应用的映射：恢复字段快照与资产引用。
func (s *Server) rollbackMapping(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	ds, ok := s.store.Datasets[r.PathValue("id")]
	if !ok {
		writeErr(w, 404, "数据集不存在")
		return
	}
	m, ok := s.store.Mappings[r.PathValue("mid")]
	if !ok || m.DatasetID != ds.ID {
		writeErr(w, 404, "映射记录不存在")
		return
	}
	if m.Status != "applied" {
		writeErr(w, 409, "仅 applied 状态的映射可回退")
		return
	}
	snap, ok := s.store.Snapshots[snapshotKey(ds.ID, m.FromVersion)]
	if !ok {
		writeErr(w, 500, "缺少回退快照")
		return
	}
	// 逆向资产引用（新名改回旧名）
	for _, c := range m.Changes {
		if c.NewName == "" {
			continue
		}
		for _, a := range s.store.Assets {
			if a.DatasetID != ds.ID {
				continue
			}
			for k, f := range a.Fields {
				if f == c.NewName {
					a.Fields[k] = c.Field
				}
			}
		}
	}
	fields := make([]Field, len(snap.Fields))
	copy(fields, snap.Fields)
	ds.Fields = fields
	for i, h := range ds.Header {
		for _, c := range m.Changes {
			if c.NewName != "" && h == c.NewName {
				ds.Header[i] = c.Field
			}
		}
	}
	ds.Version = m.FromVersion
	m.Status = "rolled_back"
	if err := s.store.save(); err != nil {
		writeErr(w, 500, "保存失败: "+err.Error())
		return
	}
	writeJSON(w, 200, m)
}

func (s *Server) listAssets(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	out := make([]*Asset, 0, len(s.store.Assets))
	for _, a := range s.store.Assets {
		out = append(out, a)
	}
	writeJSON(w, 200, out)
}

func (s *Server) createAsset(w http.ResponseWriter, r *http.Request) {
	var req Asset
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" || req.DatasetID == "" {
		writeErr(w, 400, "需提供 name 与 datasetId")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if _, ok := s.store.Datasets[req.DatasetID]; !ok {
		writeErr(w, 404, "数据集不存在")
		return
	}
	req.ID = s.store.nextID("as")
	if req.Kind == "" {
		req.Kind = "report"
	}
	s.store.Assets[req.ID] = &req
	if err := s.store.save(); err != nil {
		writeErr(w, 500, "保存失败: "+err.Error())
		return
	}
	writeJSON(w, 201, &req)
}
