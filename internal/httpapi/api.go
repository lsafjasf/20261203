package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"

	"defectreview/internal/model"
	"defectreview/internal/service"
)

type API struct {
	svc    *service.Service
	static fs.FS
}

func New(svc *service.Service, static fs.FS) http.Handler {
	api := &API{svc: svc, static: static}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", api.health)
	mux.HandleFunc("GET /api/stats", api.stats)
	mux.HandleFunc("GET /api/reports", api.listReports)
	mux.HandleFunc("GET /api/reports/{id}", api.getReport)
	mux.HandleFunc("GET /api/reports/{id}/export", api.exportReport)
	mux.HandleFunc("POST /api/intake", api.intake)
	mux.HandleFunc("POST /api/emails", api.intake)
	mux.HandleFunc("POST /api/reports/{id}/review", api.review)
	mux.HandleFunc("POST /api/reports/{id}/supplements", api.supplement)
	mux.HandleFunc("POST /api/reports/{id}/conflicts/{conflictID}/resolve", api.resolveConflict)
	mux.HandleFunc("POST /api/reports/{id}/evidence", api.addEvidence)
	mux.HandleFunc("POST /api/reports/{id}/sources/{sourceID}/withdraw", api.withdraw)
	mux.HandleFunc("POST /api/reports/{id}/enrich", api.enrich)
	mux.HandleFunc("GET /api/versions/{id}", api.getVersion)
	mux.HandleFunc("GET /api/evidence/{id}/download", api.downloadEvidence)
	mux.HandleFunc("GET /api/match", api.matchGet)
	mux.HandleFunc("POST /api/match", api.matchPost)
	mux.HandleFunc("POST /api/preview", api.preview)
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	return middleware(mux)
}

func middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; font-src 'self'; base-uri 'none'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic serving %s: %v", r.URL.Path, recovered)
				if !recorder.wroteHeader {
					writeError(recorder, http.StatusInternalServerError, "internal_error", "internal server error")
				}
			}
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, recorder.status, time.Since(start).Round(time.Millisecond))
		}()
		next.ServeHTTP(recorder, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if !r.wroteHeader {
		r.status = status
		r.wroteHeader = true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if !r.wroteHeader {
		r.wroteHeader = true
	}
	return r.ResponseWriter.Write(p)
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"now":    time.Now().UTC(),
	})
}

func (a *API) stats(w http.ResponseWriter, r *http.Request) {
	_, stats := a.svc.List("", "")
	writeJSON(w, http.StatusOK, stats)
}

func (a *API) listReports(w http.ResponseWriter, r *http.Request) {
	reports, stats := a.svc.List(r.URL.Query().Get("q"), r.URL.Query().Get("status"))
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports, "stats": stats})
}

func (a *API) getReport(w http.ResponseWriter, r *http.Request) {
	detail, err := a.svc.Get(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (a *API) exportReport(w http.ResponseWriter, r *http.Request) {
	bundle, err := a.svc.Export(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	filename := fmt.Sprintf("%s-v%d.json", bundle.Report.ID, bundle.Report.Version)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(bundle)
}

type intakeBatch struct {
	Emails []service.IntakeInput `json:"emails"`
}

type intakeItemError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
	Code  string `json:"code"`
}

func (a *API) intake(w http.ResponseWriter, r *http.Request) {
	raw, err := readBody(w, r, 12<<20)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	inputs, batch, err := parseIntake(raw)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if len(inputs) > 100 {
		writeServiceError(w, fmt.Errorf("%w: at most 100 emails per batch", model.ErrInvalid))
		return
	}
	if !batch {
		result, err := a.svc.Intake(inputs[0])
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
	results := make([]service.IntakeResult, 0, len(inputs))
	failures := make([]intakeItemError, 0)
	for index, input := range inputs {
		result, err := a.svc.Intake(input)
		if err != nil {
			failures = append(failures, intakeItemError{Index: index, Error: err.Error(), Code: errorCode(err)})
			continue
		}
		results = append(results, result)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "errors": failures})
}

func parseIntake(raw []byte) ([]service.IntakeInput, bool, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, false, fmt.Errorf("%w: empty request body", model.ErrInvalid)
	}
	if strings.HasPrefix(trimmed, "[") {
		var inputs []service.IntakeInput
		if err := json.Unmarshal(raw, &inputs); err != nil {
			return nil, true, fmt.Errorf("%w: invalid email batch: %v", model.ErrInvalid, err)
		}
		if len(inputs) == 0 {
			return nil, true, fmt.Errorf("%w: email batch is empty", model.ErrInvalid)
		}
		return inputs, true, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, false, fmt.Errorf("%w: invalid JSON: %v", model.ErrInvalid, err)
	}
	if batchRaw, ok := fields["emails"]; ok {
		var batch intakeBatch
		if err := json.Unmarshal(batchRaw, &batch.Emails); err != nil {
			return nil, true, fmt.Errorf("%w: invalid emails array: %v", model.ErrInvalid, err)
		}
		if len(batch.Emails) == 0 {
			return nil, true, fmt.Errorf("%w: email batch is empty", model.ErrInvalid)
		}
		return batch.Emails, true, nil
	}
	var input service.IntakeInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, false, fmt.Errorf("%w: invalid email: %v", model.ErrInvalid, err)
	}
	return []service.IntakeInput{input}, false, nil
}

func (a *API) review(w http.ResponseWriter, r *http.Request) {
	var input service.ReviewInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeServiceError(w, err)
		return
	}
	result, err := a.svc.Review(r.PathValue("id"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) supplement(w http.ResponseWriter, r *http.Request) {
	var input service.SupplementInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeServiceError(w, err)
		return
	}
	result, err := a.svc.Supplement(r.PathValue("id"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *API) resolveConflict(w http.ResponseWriter, r *http.Request) {
	var input service.ConflictResolutionInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeServiceError(w, err)
		return
	}
	report, err := a.svc.ResolveConflict(r.PathValue("id"), r.PathValue("conflictID"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *API) addEvidence(w http.ResponseWriter, r *http.Request) {
	var input service.EvidenceInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeServiceError(w, err)
		return
	}
	evidence, err := a.svc.AddEvidence(r.PathValue("id"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, evidence)
}

func (a *API) withdraw(w http.ResponseWriter, r *http.Request) {
	var input service.WithdrawInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeServiceError(w, err)
		return
	}
	withdrawal, report, err := a.svc.WithdrawSource(r.PathValue("id"), r.PathValue("sourceID"), input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"withdrawal": withdrawal, "report": report})
}

type enrichInput struct {
	Actor string `json:"actor"`
}

func (a *API) enrich(w http.ResponseWriter, r *http.Request) {
	var input enrichInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeServiceError(w, err)
		return
	}
	report, err := a.svc.RegenerateSuggestions(r.PathValue("id"), input.Actor)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *API) getVersion(w http.ResponseWriter, r *http.Request) {
	version, err := a.svc.Version(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, version)
}

func (a *API) downloadEvidence(w http.ResponseWriter, r *http.Request) {
	evidence, path, err := a.svc.EvidenceFile(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeServiceError(w, fmt.Errorf("%w: stored file missing", model.ErrNotFound))
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if evidence.ContentType != "" {
		w.Header().Set("Content-Type", evidence.ContentType)
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": evidence.Name}))
	http.ServeContent(w, r, evidence.Name, info.ModTime(), file)
}

func (a *API) matchGet(w http.ResponseWriter, r *http.Request) {
	title := r.URL.Query().Get("title")
	description := r.URL.Query().Get("description")
	key, candidates := a.svc.Match(title, description)
	writeJSON(w, http.StatusOK, map[string]any{"matchKey": key, "candidates": candidates})
}

type matchInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (a *API) matchPost(w http.ResponseWriter, r *http.Request) {
	var input matchInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeServiceError(w, err)
		return
	}
	key, candidates := a.svc.Match(input.Title, input.Description)
	writeJSON(w, http.StatusOK, map[string]any{"matchKey": key, "candidates": candidates})
}

func (a *API) preview(w http.ResponseWriter, r *http.Request) {
	var input service.PreviewInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.svc.Preview(input))
}

func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	reader := http.MaxBytesReader(w, r.Body, limit)
	raw, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("%w: request body too large or unreadable", model.ErrInvalid)
	}
	return raw, nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	raw, err := readBody(w, r, 16<<20)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return fmt.Errorf("%w: empty request body", model.ErrInvalid)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("%w: invalid JSON: %v", model.ErrInvalid, err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value)
}

func writeServiceError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	switch {
	case errors.Is(err, model.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, model.ErrInvalid):
		status, code = http.StatusBadRequest, "invalid"
	case errors.Is(err, model.ErrLocked):
		status, code = http.StatusConflict, "locked"
	case errors.Is(err, model.ErrConflict):
		status, code = http.StatusConflict, "conflict"
	}
	writeError(w, status, code, err.Error())
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, model.ErrNotFound):
		return "not_found"
	case errors.Is(err, model.ErrInvalid):
		return "invalid"
	case errors.Is(err, model.ErrLocked):
		return "locked"
	case errors.Is(err, model.ErrConflict):
		return "conflict"
	default:
		return "internal_error"
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message, "code": code})
}
