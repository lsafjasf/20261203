// Package server 用 Go 标准库 net/http 暴露 REST API 并托管原生 HTML/JS 页面。
package server

import (
	"net/http"
	"time"

	"tripapp/internal/mocksvc"
	"tripapp/internal/planner"
	webstatic "tripapp/web"
)

// Server 聚合规划引擎。
type Server struct {
	planner *planner.Planner
	mock    *mocksvc.MockService
}

// New 构建 HTTP Server。
func New(p *planner.Planner, m *mocksvc.MockService) *Server {
	return &Server{planner: p, mock: m}
}

// Handler 注册全部路由，仅依赖标准库。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /", http.FileServerFS(webstatic.FS()))

	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/offers", s.handleOffers)
	mux.HandleFunc("POST /api/plans/{id}/refresh", s.handleRefresh)
	mux.HandleFunc("POST /api/plans/{id}/validate", s.handleValidate)
	mux.HandleFunc("POST /api/plans/{id}/items/{itemId}/confirm", s.handleConfirm)
	mux.HandleFunc("POST /api/plans/{id}/items/{itemId}/reschedule", s.handleReschedule)
	mux.HandleFunc("POST /api/orders/{orderId}/cancel", s.handleCancelOrder)
	mux.HandleFunc("POST /api/mock/price", s.handleMockPrice)
	mux.HandleFunc("POST /api/mock/availability", s.handleMockAvailability)
	mux.HandleFunc("POST /api/mock/shift-slot", s.handleMockShift)
	mux.HandleFunc("POST /api/mock/advance", s.handleMockAdvance)

	return logging(mux)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.planner.RefreshAll()
	writeJSON(w, http.StatusOK, map[string]any{
		"now":     s.mock.Now(),
		"plans":   s.planner.ListPlans(),
		"orders":  s.planner.Orders(),
		"expired": s.planner.ExpiredEntries(),
	})
}

func (s *Server) handleOffers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"now":    s.mock.Now(),
		"offers": s.mock.Offers(),
	})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	changed := s.planner.RefreshExpiry(r.PathValue("id"))
	plan, ok := s.planner.GetPlan(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "方案不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "changed": changed})
}

func (s *Server) handleValidate(w http.ResponseWriter, r *http.Request) {
	report, err := s.planner.Validate(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	plan, _ := s.planner.GetPlan(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "report": report})
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	order, err := s.planner.ConfirmItem(r.PathValue("id"), r.PathValue("itemId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	plan, _ := s.planner.GetPlan(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"order": order, "plan": plan})
}

func (s *Server) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	order, err := s.planner.CancelOrder(r.PathValue("orderId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order})
}

type rescheduleRequest struct {
	TargetSlotID string `json:"targetSlotId"`
}

func (s *Server) handleReschedule(w http.ResponseWriter, r *http.Request) {
	var req rescheduleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	result, err := s.planner.Reschedule(r.PathValue("id"), r.PathValue("itemId"), req.TargetSlotID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type priceRequest struct {
	OfferID string  `json:"offerId"`
	Delta   float64 `json:"delta"`
}

func (s *Server) handleMockPrice(w http.ResponseWriter, r *http.Request) {
	var req priceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	price, err := s.mock.AdjustPrice(req.OfferID, req.Delta)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"offerId": req.OfferID, "price": price})
}

type availabilityRequest struct {
	OfferID   string `json:"offerId"`
	SlotID    string `json:"slotId"`
	Available bool   `json:"available"`
}

func (s *Server) handleMockAvailability(w http.ResponseWriter, r *http.Request) {
	var req availabilityRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.mock.SetAvailability(req.OfferID, req.SlotID, req.Available); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type shiftRequest struct {
	OfferID string `json:"offerId"`
	SlotID  string `json:"slotId"`
	Hours   int    `json:"hours"`
}

func (s *Server) handleMockShift(w http.ResponseWriter, r *http.Request) {
	var req shiftRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	slot, err := s.mock.ShiftSlot(req.OfferID, req.SlotID, time.Duration(req.Hours)*time.Hour)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"slot": slot})
}

type advanceRequest struct {
	Hours int `json:"hours"`
}

func (s *Server) handleMockAdvance(w http.ResponseWriter, r *http.Request) {
	var req advanceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.mock.AdvanceClock(time.Duration(req.Hours) * time.Hour)
	writeJSON(w, http.StatusOK, map[string]any{"now": now})
}
