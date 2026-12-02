package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

type server struct {
	store *Store
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func main() {
	store, err := NewStore("data")
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	s := &server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/experiments", s.listExperiments)
	mux.HandleFunc("GET /api/experiments/{id}", s.getExperiment)
	mux.HandleFunc("GET /api/experiments/{id}/validation", s.getValidation)
	mux.HandleFunc("POST /api/experiments/{id}/conclusions/generate", s.generateConclusions)
	mux.HandleFunc("POST /api/experiments/{id}/backfill", s.backfillExperiment)
	mux.HandleFunc("GET /api/conclusions", s.listConclusions)
	mux.HandleFunc("PUT /api/conclusions/{id}", s.editConclusion)
	mux.HandleFunc("GET /api/backfill-records", s.listBackfills)
	mux.HandleFunc("GET /api/mock/insight", s.getMockInsight)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":8080"
	log.Printf("实验结论文本生成器已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func (s *server) listExperiments(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, s.store.Experiments)
}

func (s *server) getExperiment(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	exp := s.store.findExperiment(r.PathValue("id"))
	if exp == nil {
		writeErr(w, http.StatusNotFound, "实验不存在")
		return
	}
	writeJSON(w, http.StatusOK, exp)
}

func (s *server) getValidation(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	exp := s.store.findExperiment(r.PathValue("id"))
	if exp == nil {
		writeErr(w, http.StatusNotFound, "实验不存在")
		return
	}
	writeJSON(w, http.StatusOK, ValidateExperiment(exp))
}

// generateConclusions 读取实验组、对照组与指标结果，生成结论文本并写入 JSON。
func (s *server) generateConclusions(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	exp := s.store.findExperiment(r.PathValue("id"))
	if exp == nil {
		writeErr(w, http.StatusNotFound, "实验不存在")
		return
	}
	rep := ValidateExperiment(exp)
	var out []Conclusion
	for _, m := range exp.Metrics {
		existing := -1
		for i := range s.store.Conclusions {
			c := &s.store.Conclusions[i]
			if c.ExperimentID == exp.ID && c.MetricID == m.MetricID {
				existing = i
				break
			}
		}
		if existing >= 0 {
			c := &s.store.Conclusions[existing]
			if c.ManuallyEdited {
				out = append(out, *c) // 人工修改锁定，不覆盖
				continue
			}
			fresh := buildConclusion(exp, m, rep, c.ID, c.Version+1)
			fresh.Evidence = c.Evidence // 证据锁定
			s.store.Conclusions[existing] = fresh
			out = append(out, fresh)
			continue
		}
		id := fmt.Sprintf("c-%d", time.Now().UnixNano()+int64(len(out)))
		fresh := buildConclusion(exp, m, rep, id, 1)
		s.store.Conclusions = append(s.store.Conclusions, fresh)
		out = append(out, fresh)
	}
	if err := s.store.saveConclusions(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// editConclusion 人工修改结论文本：置锁定标记，证据不可改。
func (s *server) editConclusion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeErr(w, http.StatusBadRequest, "请求体需包含非空 text 字段")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	c := s.store.findConclusion(r.PathValue("id"))
	if c == nil {
		writeErr(w, http.StatusNotFound, "结论不存在")
		return
	}
	c.Text = body.Text
	c.ManuallyEdited = true
	c.UpdatedAt = time.Now().UTC()
	if err := s.store.saveConclusions(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// backfillExperiment 数据回填：更新指标结果，仅重算依赖结论。
func (s *server) backfillExperiment(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Metrics []MetricResult `json:"metrics"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Metrics) == 0 {
		writeErr(w, http.StatusBadRequest, "请求体需包含非空 metrics 数组")
		return
	}
	s.store.mu.Lock()
	exp := s.store.findExperiment(r.PathValue("id"))
	if exp == nil {
		s.store.mu.Unlock()
		writeErr(w, http.StatusNotFound, "实验不存在")
		return
	}
	var changed []string
	for _, nm := range body.Metrics {
		found := false
		for i := range exp.Metrics {
			if exp.Metrics[i].MetricID == nm.MetricID {
				exp.Metrics[i] = nm
				found = true
				break
			}
		}
		if !found {
			exp.Metrics = append(exp.Metrics, nm)
		}
		changed = append(changed, nm.MetricID)
	}
	if err := s.store.saveExperiments(); err != nil {
		s.store.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.mu.Unlock()
	rec, err := s.store.backfill(exp, changed)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *server) listConclusions(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	expID := r.URL.Query().Get("experiment_id")
	out := []Conclusion{}
	for _, c := range s.store.Conclusions {
		if expID == "" || c.ExperimentID == expID {
			out = append(out, c)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) listBackfills(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	writeJSON(w, http.StatusOK, s.store.Backfills)
}

// getMockInsight 本地 mock：返回风险说明与后续建议。
func (s *server) getMockInsight(w http.ResponseWriter, r *http.Request) {
	expID := r.URL.Query().Get("experiment_id")
	metricID := r.URL.Query().Get("metric_id")
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	exp := s.store.findExperiment(expID)
	if exp == nil {
		writeErr(w, http.StatusNotFound, "实验不存在")
		return
	}
	for _, m := range exp.Metrics {
		if m.MetricID == metricID {
			writeJSON(w, http.StatusOK, mockInsight(ValidateExperiment(exp), m))
			return
		}
	}
	writeErr(w, http.StatusNotFound, "指标不存在")
}
