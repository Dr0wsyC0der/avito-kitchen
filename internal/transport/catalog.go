package transport

import (
	"errors"
	"fmt"
	"github.com/Dr0wsyC0der/avito-kitchen/api"
	"github.com/Dr0wsyC0der/avito-kitchen/api/contract"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"net/http"
)

type Server struct{ q *db.Queries }

func New(pool *pgxpool.Pool) (*http.ServeMux, error) {
	spec, err := contract.GetSwagger()
	if err != nil {
		return nil, err
	}
	s := &Server{q: db.New(pool)}
	return app.Routes(spec, api.Kitchen, contract.HandlerWithOptions(s, contract.StdHTTPServerOptions{ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
		app.Error(w, 400, "INVALID_REQUEST", "Invalid parameter")
	}})), nil
}
func fail(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		app.Error(w, 404, "NOT_FOUND", "Resource not found")
		return
	}
	slog.Error("operation failed", "request_id", w.Header().Get("X-Request-ID"), "type", fmt.Sprintf("%T", err))
	app.Error(w, 500, "INTERNAL", "Internal error")
}
func value[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}
func venue(v db.Restaurant) contract.Venue {
	return contract.Venue{Id: uuid.MustParse(v.ID), Kind: v.Kind, Name: v.Name, IsOpen: v.IsOpen}
}
func (s *Server) ListVenues(w http.ResponseWriter, r *http.Request, p contract.ListVenuesParams) {
	rows, err := s.q.Venues(r.Context(), db.VenuesParams{Term: value(p.Q, ""), Kind: value(p.Kind, ""), Opened: p.Open, Amount: int32(value(p.Limit, 20)), Skip: int32(value(p.Offset, 0))})
	if err != nil {
		fail(w, err)
		return
	}
	list := make([]contract.Venue, len(rows))
	for i, v := range rows {
		list[i] = venue(v)
	}
	app.JSON(w, 200, list)
}
func (s *Server) VenueByID(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	row, err := s.q.Venue(r.Context(), id.String())
	if err != nil {
		fail(w, err)
		return
	}
	app.JSON(w, 200, venue(row))
}
func (s *Server) Menu(w http.ResponseWriter, r *http.Request, id uuid.UUID, p contract.MenuParams) {
	if _, err := s.q.Venue(r.Context(), id.String()); err != nil {
		fail(w, err)
		return
	}
	s.products(w, r, db.ProductsParams{Owner: id.String(), Category: value(p.Category, ""), Amount: int32(value(p.Limit, 20)), Skip: int32(value(p.Offset, 0))})
}
func (s *Server) Search(w http.ResponseWriter, r *http.Request, p contract.SearchParams) {
	s.products(w, r, db.ProductsParams{Term: p.Q, Amount: int32(value(p.Limit, 20)), Skip: int32(value(p.Offset, 0))})
}
func (s *Server) products(w http.ResponseWriter, r *http.Request, p db.ProductsParams) {
	rows, err := s.q.Products(r.Context(), p)
	if err != nil {
		fail(w, err)
		return
	}
	list := make([]contract.Product, len(rows))
	for i, v := range rows {
		var free *int32
		if v.StockQuantity != nil {
			n := *v.StockQuantity - v.ReservedQuantity
			free = &n
		}
		list[i] = contract.Product{Id: uuid.MustParse(v.ID), RestaurantId: uuid.MustParse(v.RestaurantID), Category: v.Category, Name: v.Name, ExternalId: v.ExternalID, Price: v.Price, Stopped: v.Stopped, AvailableQuantity: free}
	}
	app.JSON(w, 200, list)
}
