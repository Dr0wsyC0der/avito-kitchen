package restaurant

import (
	"encoding/json"
	"github.com/Dr0wsyC0der/avito-kitchen/api/contract"
	"github.com/Dr0wsyC0der/avito-kitchen/api/staff"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/restaurant/localdb"
	"github.com/google/uuid"
	"io"
	"net/http"
)

// Снимок из успешного ответа виден сразу. Повторный webhook с той же версией безопасен.
func (s *Server) result(w http.ResponseWriter, r *http.Request, res *http.Response, err error) {
	if err != nil {
		app.Error(w, 503, "UNAVAILABLE", "Platform unavailable")
		return
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == 204 {
		w.WriteHeader(204)
		return
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || !json.Valid(data) {
		app.Error(w, 503, "UNAVAILABLE", "Invalid platform response")
		return
	}
	if res.StatusCode == 200 {
		var v staff.Ticket
		if json.Unmarshal(data, &v) != nil || save(r.Context(), localdb.New(s.pool), v) != nil {
			app.Error(w, 503, "SYNC_FAILED", "Refresh order status")
			return
		}
	}
	app.JSON(w, res.StatusCode, json.RawMessage(data))
}
func (s *Server) SetOpen(w http.ResponseWriter, r *http.Request, _ staff.SetOpenParams) {
	res, err := s.client.SetOpenWithBody(r.Context(), &contract.SetOpenParams{XAPIKey: s.cfg.Partner}, "application/json", r.Body)
	s.result(w, r, res, err)
}
func (s *Server) SyncMenu(w http.ResponseWriter, r *http.Request, _ staff.SyncMenuParams) {
	res, err := s.client.SyncMenuWithBody(r.Context(), &contract.SyncMenuParams{XAPIKey: s.cfg.Partner}, "application/json", r.Body)
	s.result(w, r, res, err)
}
func (s *Server) EditItem(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ staff.EditItemParams) {
	res, err := s.client.EditItemWithBody(r.Context(), id, &contract.EditItemParams{XAPIKey: s.cfg.Partner}, "application/json", r.Body)
	s.result(w, r, res, err)
}
func (s *Server) SetStock(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ staff.SetStockParams) {
	res, err := s.client.SetStockWithBody(r.Context(), id, &contract.SetStockParams{XAPIKey: s.cfg.Partner}, "application/json", r.Body)
	s.result(w, r, res, err)
}
func (s *Server) Accept(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ staff.AcceptParams) {
	res, err := s.client.Accept(r.Context(), id, &contract.AcceptParams{XAPIKey: s.cfg.Partner})
	s.result(w, r, res, err)
}
func (s *Server) Reject(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ staff.RejectParams) {
	res, err := s.client.RejectWithBody(r.Context(), id, &contract.RejectParams{XAPIKey: s.cfg.Partner}, "application/json", r.Body)
	s.result(w, r, res, err)
}
func (s *Server) Advance(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ staff.AdvanceParams) {
	res, err := s.client.AdvanceWithBody(r.Context(), id, &contract.AdvanceParams{XAPIKey: s.cfg.Partner}, "application/json", r.Body)
	s.result(w, r, res, err)
}
