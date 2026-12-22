package transport

import (
	"encoding/json"
	"github.com/Dr0wsyC0der/avito-kitchen/api/contract"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/google/uuid"
	"net/http"
)

func read(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		app.Error(w, 400, "INVALID_REQUEST", "Invalid JSON")
		return false
	}
	return true
}
func respond(w http.ResponseWriter, code int, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	if code == 204 {
		w.WriteHeader(code)
		return
	}
	app.JSON(w, code, v)
}
func basket(id uuid.UUID, choices []contract.Choice, address string) order.Basket {
	b := order.Basket{Venue: id.String(), Address: address}
	for _, v := range choices {
		b.Items = append(b.Items, order.Choice{ID: v.ItemId.String(), Price: v.Price, Quantity: v.Quantity})
	}
	return b
}
func (s *Server) Preview(w http.ResponseWriter, r *http.Request) {
	var body contract.Basket
	if !read(w, r, &body) {
		return
	}
	v, err := s.store.Preview(r.Context(), basket(body.RestaurantId, body.Items, ""))
	respond(w, 200, v, err)
}
func (s *Server) Create(w http.ResponseWriter, r *http.Request, p contract.CreateParams) {
	var body contract.Checkout
	if !read(w, r, &body) {
		return
	}
	v, err := s.store.Create(r.Context(), basket(body.RestaurantId, body.Items, body.Address), p.IdempotencyKey)
	respond(w, 201, v, err)
}
func (s *Server) GetOrder(w http.ResponseWriter, r *http.Request, id uuid.UUID, p contract.GetOrderParams) {
	v, err := s.store.Get(r.Context(), id.String(), order.Action{Actor: "guest", Token: p.XOrderToken})
	respond(w, 200, v, err)
}
func (s *Server) Cancel(w http.ResponseWriter, r *http.Request, id uuid.UUID, p contract.CancelParams) {
	v, err := s.store.Move(r.Context(), id.String(), order.Action{Actor: "guest", Token: p.XOrderToken, Target: "CANCELLED"})
	respond(w, 200, v, err)
}
