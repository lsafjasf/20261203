// Package server exposes the feedback merge workflow over HTTP using only the
// standard library. HTML/JavaScript pages are served as static assets; all
// data endpoints speak JSON.
package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"
	"strings"

	"feedbackmerge/internal/match"
	"feedbackmerge/internal/mockai"
	"feedbackmerge/internal/store"
)

type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

func New(st *store.Store) *Server {
	s := &Server{store: st, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/reports", s.listReports)
	s.mux.HandleFunc("POST /api/reports", s.ingestReport)
	s.mux.HandleFunc("GET /api/clusters", s.listClusters)
	s.mux.HandleFunc("GET /api/clusters/{id}", s.getCluster)
	s.mux.HandleFunc("POST /api/clusters", s.merge)
	s.mux.HandleFunc("POST /api/clusters/{id}/comments", s.addComment)
	s.mux.HandleFunc("POST /api/splits", s.split)
	s.mux.HandleFunc("GET /api/snapshots", s.listSnapshots)
	s.mux.HandleFunc("POST /api/scan", s.scan)
	s.mux.HandleFunc("GET /api/candidates", s.listCandidates)
	s.mux.HandleFunc("POST /api/candidates/status", s.candidateStatus)
	s.mux.HandleFunc("POST /api/withdrawals/attachment", s.withdrawAttachment)
	s.mux.HandleFunc("POST /api/withdrawals/source", s.withdrawSource)
	s.mux.HandleFunc("GET /api/audit", s.listAudit)
	s.mux.HandleFunc("GET /api/mock/gaps", s.mockGaps)
	s.mux.Handle("/", http.FileServer(http.Dir("web")))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func actor(r *http.Request) string {
	if a := r.Header.Get("X-Actor"); strings.TrimSpace(a) != "" {
		return a
	}
	return "reviewer"
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	reports, err := s.store.ListReports()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(reports, func(i, j int) bool { return reports[i].CreatedAt.After(reports[j].CreatedAt) })
	writeJSON(w, http.StatusOK, reports)
}

func (s *Server) ingestReport(w http.ResponseWriter, r *http.Request) {
	var rep store.Report
	if err := decode(r, &rep); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.IngestReport(&rep); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, rep)
}

func (s *Server) listClusters(w http.ResponseWriter, r *http.Request) {
	clusters, err := s.store.ListClusters()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(clusters, func(i, j int) bool { return clusters[i].UpdatedAt.After(clusters[j].UpdatedAt) })
	writeJSON(w, http.StatusOK, clusters)
}

func (s *Server) getCluster(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetCluster(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type mergeReq struct {
	ClusterID string   `json:"clusterId"`
	ReportIDs []string `json:"reportIds"`
	Title     string   `json:"title"`
	Reason    string   `json:"reason"`
}

func (s *Server) merge(w http.ResponseWriter, r *http.Request) {
	var req mergeReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(req.ReportIDs) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("reportIds must not be empty"))
		return
	}
	c, err := s.store.Merge(req.ClusterID, req.ReportIDs, req.Title, req.Reason, actor(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type splitReq struct {
	ReportID string `json:"reportId"`
	Reason   string `json:"reason"`
}

func (s *Server) split(w http.ResponseWriter, r *http.Request) {
	var req splitReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	snap, err := s.store.Split(req.ReportID, req.Reason, actor(r))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) {
	snaps, err := s.store.ListSnapshots()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, snaps)
}

type commentReq struct {
	Author string `json:"author"`
	Body   string `json:"body"`
}

func (s *Server) addComment(w http.ResponseWriter, r *http.Request) {
	var req commentReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Author == "" {
		req.Author = actor(r)
	}
	c, err := s.store.AddComment(r.PathValue("id"), req.Author, req.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// scan runs the incremental matching engine. It only replaces candidate
// suggestions; Clusters are never read or written by this path.
func (s *Server) scan(w http.ResponseWriter, r *http.Request) {
	reports, err := s.store.ListReports()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	candidates := match.Scan(reports)
	if err := s.store.ReplaceCandidates(candidates); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidates": candidates, "count": len(candidates)})
}

func (s *Server) listCandidates(w http.ResponseWriter, r *http.Request) {
	candidates, err := s.store.ListCandidates()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Score > candidates[j].Score })
	writeJSON(w, http.StatusOK, candidates)
}

type statusReq struct {
	ReportA string `json:"reportA"`
	ReportB string `json:"reportB"`
	Status  string `json:"status"`
}

func (s *Server) candidateStatus(w http.ResponseWriter, r *http.Request) {
	var req statusReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Status != "accepted" && req.Status != "dismissed" && req.Status != "open" {
		writeErr(w, http.StatusBadRequest, errors.New("status must be open, accepted or dismissed"))
		return
	}
	if err := s.store.SetCandidateStatus(req.ReportA, req.ReportB, req.Status, actor(r)); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
}

type attachmentWithdrawal struct {
	ReportID     string `json:"reportId"`
	AttachmentID string `json:"attachmentId"`
}

func (s *Server) withdrawAttachment(w http.ResponseWriter, r *http.Request) {
	var req attachmentWithdrawal
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.WithdrawAttachment(req.ReportID, req.AttachmentID, actor(r)); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"withdrawn": req.AttachmentID})
}

type sourceWithdrawal struct {
	Source string `json:"source"`
}

func (s *Server) withdrawSource(w http.ResponseWriter, r *http.Request) {
	var req sourceWithdrawal
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	n, err := s.store.WithdrawSource(req.Source, actor(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": req.Source, "reportsAffected": n})
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.ListAudit()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

// mockGaps returns locally generated evidence gaps for any report pair, used
// by the review page to explain missing evidence before a merge.
func (s *Server) mockGaps(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.GetReport(r.URL.Query().Get("a"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	b, err := s.store.GetReport(r.URL.Query().Get("b"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"similarReasons": mockai.SimilarReasons(*a, *b, 0, 0, 0),
		"evidenceGaps":   mockai.EvidenceGaps(*a, *b),
	})
}
