package httpapi

import (
	"net/http"
	"strconv"

	"evalset/internal/service"
)

func (handler *Handler) routes() {
	mux := handler.mux
	mux.HandleFunc("GET /api/coverage", handler.getCoverage)
	mux.HandleFunc("GET /api/samples", handler.listSamples)
	mux.HandleFunc("POST /api/imports", handler.importSamples)
	mux.HandleFunc("GET /api/imports", handler.listBatches)
	mux.HandleFunc("POST /api/samples/{id}/withdraw", handler.withdrawSample)
	mux.HandleFunc("GET /api/snapshots", handler.listSnapshots)
	mux.HandleFunc("GET /api/snapshots/{id}", handler.getSnapshot)
	mux.HandleFunc("GET /api/withdrawals", handler.listWithdrawals)
	mux.HandleFunc("GET /api/corpus", handler.listCorpus)
	mux.HandleFunc("GET /api/suggestions", handler.listSuggestions)
	mux.HandleFunc("POST /api/privacy-scan", handler.scanPrivacy)
	mux.Handle("/", http.FileServer(http.FS(staticFiles())))
}

func (handler *Handler) getCoverage(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.Coverage())
}

func (handler *Handler) listSamples(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.Samples())
}

func (handler *Handler) importSamples(writer http.ResponseWriter, request *http.Request) {
	var req service.ImportRequest
	if err := decodeJSON(request, &req); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	result, err := handler.svc.Import(req)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, result)
}

func (handler *Handler) listBatches(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.Batches())
}

func (handler *Handler) withdrawSample(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	record, err := handler.svc.Withdraw(request.PathValue("id"), body.Reason)
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, record)
}

func (handler *Handler) listSnapshots(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.Snapshots())
}

func (handler *Handler) getSnapshot(writer http.ResponseWriter, request *http.Request) {
	snapshot, err := handler.svc.Snapshot(request.PathValue("id"))
	if err != nil {
		mapStatus(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, snapshot)
}

func (handler *Handler) listWithdrawals(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.Withdrawals())
}

func (handler *Handler) listCorpus(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, handler.svc.Corpus())
}

func (handler *Handler) listSuggestions(writer http.ResponseWriter, request *http.Request) {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	writeJSON(writer, http.StatusOK, handler.svc.Suggestions(limit))
}

func (handler *Handler) scanPrivacy(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"content": body.Content,
		"hits":    handler.svc.PrivacyScan(body.Content),
	})
}
