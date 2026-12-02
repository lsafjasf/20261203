package main

import "net/http"

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	var input FeedbackInput
	if !decodeJSON(w, r, &input) {
		return
	}
	result, err := s.service.Ingest(input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusCreated
	if result.Duplicate {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}

func (s *Server) handleListCandidates(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	items := s.service.ListSamples(query.Get("status"), query.Get("source"), query.Get("q"))
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(items),
		"items": items,
	})
}

func (s *Server) handleCandidateDetail(w http.ResponseWriter, r *http.Request) {
	sample, err := s.service.GetSample(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sample)
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	var request ReviewRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	sample, err := s.service.Review(r.PathValue("id"), request)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sample)
}

func (s *Server) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	var request WithdrawRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	record, sample, err := s.service.Withdraw(r.PathValue("id"), request)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"withdrawal": record,
		"sample":     sample,
	})
}

func (s *Server) handleMockRun(w http.ResponseWriter, r *http.Request) {
	result, err := s.service.RunSnapshotSample(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListWithdrawals(w http.ResponseWriter, r *http.Request) {
	records := s.service.ListWithdrawals()
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(records),
		"items": records,
	})
}

func (s *Server) handleDistribution(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.Distribution())
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.service.Snapshot())
}

func (s *Server) handleMockRespond(w http.ResponseWriter, r *http.Request) {
	var request MockRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Prompt == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":  "validation_failed",
			"issues": []string{"prompt is required"},
		})
		return
	}
	response := NewMockResponder().Respond(request)
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleRunAllRegression(w http.ResponseWriter, r *http.Request) {
	results := s.service.RunAllSnapshot()
	passed := 0
	for _, result := range results {
		if result.Pass {
			passed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(results),
		"passed":  passed,
		"failed":  len(results) - passed,
		"results": results,
	})
}
