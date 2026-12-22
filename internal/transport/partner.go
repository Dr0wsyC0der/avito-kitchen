package transport

import (
	"context"
	"errors"
	"github.com/Dr0wsyC0der/avito-kitchen/api/contract"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen/db"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
)

type ownerKey struct{}

func (s *Server) partner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/partner/") {
			id, err := s.store.Owner(r.Context(), r.Header.Get("X-API-Key"))
			if errors.Is(err, pgx.ErrNoRows) {
				app.Error(w, 401, "UNAUTHORIZED", "Invalid API key")
				return
			}
			if err != nil {
				fail(w, err)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), ownerKey{}, id))
		}
		next.ServeHTTP(w, r)
	})
}
func owner(r *http.Request) string { return r.Context().Value(ownerKey{}).(string) }
func (s *Server) Queue(w http.ResponseWriter, r *http.Request, p contract.QueueParams) {
	v, err := s.store.Queue(r.Context(), owner(r), value(p.Status, ""), int32(value(p.Limit, 20)), int32(value(p.Offset, 0)))
	respond(w, 200, v, err)
}
func (s *Server) Inspect(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ contract.InspectParams) {
	v, err := s.store.Get(r.Context(), id.String(), order.Action{Actor: "partner", Owner: owner(r)})
	respond(w, 200, v, err)
}
func (s *Server) move(w http.ResponseWriter, r *http.Request, id uuid.UUID, target, reason string) {
	v, err := s.store.Move(r.Context(), id.String(), order.Action{Actor: "partner", Owner: owner(r), Target: target, Reason: reason})
	respond(w, 200, v, err)
}
func (s *Server) Accept(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ contract.AcceptParams) {
	s.move(w, r, id, "ACCEPTED", "")
}
func (s *Server) Reject(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ contract.RejectParams) {
	var v contract.Rejection
	if read(w, r, &v) {
		s.move(w, r, id, "REJECTED", v.Reason)
	}
}
func (s *Server) Advance(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ contract.AdvanceParams) {
	var v contract.Progress
	if read(w, r, &v) {
		s.move(w, r, id, string(v.Status), "")
	}
}
func (s *Server) SetOpen(w http.ResponseWriter, r *http.Request, _ contract.SetOpenParams) {
	var v contract.Availability
	if !read(w, r, &v) {
		return
	}
	respond(w, 204, nil, s.q.Availability(r.Context(), db.AvailabilityParams{ID: owner(r), IsOpen: v.IsOpen}))
}
func (s *Server) SetStock(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ contract.SetStockParams) {
	var v contract.Stock
	if read(w, r, &v) {
		respond(w, 204, nil, s.store.Stock(r.Context(), owner(r), id.String(), v.StockQuantity))
	}
}
func (s *Server) EditItem(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ contract.EditItemParams) {
	var v contract.Edit
	if read(w, r, &v) {
		respond(w, 204, nil, s.store.Edit(r.Context(), owner(r), id.String(), v.Price, v.Stopped))
	}
}
func (s *Server) SyncMenu(w http.ResponseWriter, r *http.Request, _ contract.SyncMenuParams) {
	var v contract.Batch
	if !read(w, r, &v) {
		return
	}
	items := make([]kitchen.Listing, len(v.Items))
	for i, p := range v.Items {
		items[i] = kitchen.Listing{Category: p.Category, Name: p.Name, ExternalID: p.ExternalId, Price: p.Price, Stock: p.StockQuantity, Stopped: p.Stopped}
	}
	respond(w, 204, nil, s.store.Sync(r.Context(), owner(r), items))
}
