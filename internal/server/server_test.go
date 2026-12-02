package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"toolconfirm/internal/confirm"
	"toolconfirm/internal/server"
)

func TestEndToEndConfirmationFlow(t *testing.T) {
	store := confirm.NewStore(nil, nil)
	handler := server.New(store).Handler()

	body := []byte(`{"tool":"delete_file","params":{"path":"/tmp/a.txt"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/actions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var confirmation map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &confirmation); err != nil {
		t.Fatalf("decode confirmation: %v", err)
	}
	id, _ := confirmation["id"].(string)
	planHash, _ := confirmation["plan"].(map[string]any)["hash"].(string)
	if id == "" || planHash == "" {
		t.Fatalf("missing id/hash: %+v", confirmation)
	}

	// Confirmation page is served as native HTML.
	pageReq := httptest.NewRequest(http.MethodGet, "/confirm/"+id, nil)
	pageRec := httptest.NewRecorder()
	handler.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusOK || !bytes.Contains(pageRec.Body.Bytes(), []byte("工具执行确认")) {
		t.Fatalf("confirmation page failed: status=%d", pageRec.Code)
	}

	// Approving with a wrong plan version is refused.
	badBody := []byte(`{"planHash":"0000000000000000"}`)
	badReq := httptest.NewRequest(http.MethodPost, "/api/confirmations/"+id+"/approve", bytes.NewReader(badBody))
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusConflict {
		t.Fatalf("wrong-hash approve status = %d, want 409", badRec.Code)
	}

	// Approve bound to the concrete hash, then execute.
	okBody := []byte(`{"planHash":"` + planHash + `"}`)
	approveReq := httptest.NewRequest(http.MethodPost, "/api/confirmations/"+id+"/approve", bytes.NewReader(okBody))
	approveRec := httptest.NewRecorder()
	handler.ServeHTTP(approveRec, approveReq)
	if approveRec.Code != http.StatusOK {
		t.Fatalf("approve status = %d, body = %s", approveRec.Code, approveRec.Body.String())
	}

	executeReq := httptest.NewRequest(http.MethodPost, "/api/confirmations/"+id+"/execute", nil)
	executeRec := httptest.NewRecorder()
	handler.ServeHTTP(executeRec, executeReq)
	if executeRec.Code != http.StatusOK {
		t.Fatalf("execute status = %d, body = %s", executeRec.Code, executeRec.Body.String())
	}
	var executed map[string]any
	if err := json.Unmarshal(executeRec.Body.Bytes(), &executed); err != nil {
		t.Fatalf("decode execution: %v", err)
	}
	if executed["status"] != "executed" {
		t.Fatalf("status = %v, want executed", executed["status"])
	}

	// Re-execution is idempotent: same confirmation, still HTTP 200.
	againRec := httptest.NewRecorder()
	handler.ServeHTTP(againRec, httptest.NewRequest(http.MethodPost, "/api/confirmations/"+id+"/execute", nil))
	if againRec.Code != http.StatusOK {
		t.Fatalf("idempotent execute status = %d", againRec.Code)
	}
}

func TestUnknownConfirmationReturns404(t *testing.T) {
	handler := server.New(confirm.NewStore(nil, nil)).Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/confirmations/missing", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
