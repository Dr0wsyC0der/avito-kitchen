package restaurant

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/Dr0wsyC0der/avito-kitchen/api"
	"github.com/Dr0wsyC0der/avito-kitchen/api/contract"
	"github.com/Dr0wsyC0der/avito-kitchen/api/staff"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/restaurant/localdb"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/webhook"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/http"
	"time"
)

type Config struct{ URL, Partner, Staff, Secret string }
type Server struct {
	pool   *pgxpool.Pool
	cfg    Config
	client *contract.Client
}

func New(pool *pgxpool.Pool, cfg Config) (*http.ServeMux, error) {
	if cfg.Partner == "" || cfg.Secret == "" || cfg.Staff == "" {
		return nil, errors.New("missing restaurant credentials")
	}
	c, err := contract.NewClient(cfg.URL, contract.WithHTTPClient(&http.Client{Timeout: 5 * time.Second}))
	if err != nil {
		return nil, err
	}
	s := &Server{pool, cfg, c}
	spec, err := staff.GetSpec()
	if err != nil {
		return nil, err
	}
	router := staff.HandlerWithOptions(s, staff.StdHTTPServerOptions{ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
		app.Error(w, 400, "INVALID_REQUEST", "Invalid parameter")
	}})
	return app.Routes(spec, api.Restaurant, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/webhooks/orders" && subtle.ConstantTimeCompare([]byte(cfg.Staff), []byte(r.Header.Get("X-Staff-Key"))) != 1 {
			app.Error(w, 401, "UNAUTHORIZED", "Invalid staff key")
			return
		}
		router.ServeHTTP(w, r)
	})), nil
}
func (s *Server) Webhook(w http.ResponseWriter, r *http.Request, p staff.WebhookParams) {
	raw, err := io.ReadAll(r.Body)
	if err != nil || !webhook.Verify(s.cfg.Secret, raw, p.XSignature) {
		app.Error(w, 401, "BAD_SIGNATURE", "Invalid signature")
		return
	}
	var v staff.Event
	if json.Unmarshal(raw, &v) != nil || v.EventVersion != v.Order.Version || v.EventType != string(v.Order.Status) {
		app.Error(w, 422, "INVALID_EVENT", "Inconsistent snapshot")
		return
	}
	ctx := r.Context()
	err = storage.Within(ctx, s.pool, func(tx pgx.Tx) error {
		q := localdb.New(tx)
		n, err := q.Receive(ctx, v.EventId.String())
		if err != nil || n == 0 {
			return err
		}
		return save(ctx, q, v.Order)
	})
	if err != nil {
		app.Error(w, 503, "UNAVAILABLE", "Inbox unavailable")
		return
	}
	w.WriteHeader(204)
}
func save(ctx context.Context, q *localdb.Queries, v staff.Ticket) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return q.Save(ctx, localdb.SaveParams{ID: v.Id.String(), Version: v.Version, Status: string(v.Status), Snapshot: data, CreatedAt: v.CreatedAt})
}
func (s *Server) Inspect(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ staff.InspectParams) {
	raw, err := localdb.New(s.pool).Inspect(r.Context(), id.String())
	if errors.Is(err, pgx.ErrNoRows) {
		app.Error(w, 404, "NOT_FOUND", "Order not received")
		return
	}
	if err != nil {
		app.Error(w, 503, "UNAVAILABLE", "Inbox unavailable")
		return
	}
	app.JSON(w, 200, json.RawMessage(raw))
}
func (s *Server) Queue(w http.ResponseWriter, r *http.Request, p staff.QueueParams) {
	args := localdb.ListParams{Amount: 20}
	if p.Status != nil {
		args.Filter = *p.Status
	}
	if p.Limit != nil {
		args.Amount = int32(*p.Limit)
	}
	if p.Offset != nil {
		args.Skip = int32(*p.Offset)
	}
	data, err := localdb.New(s.pool).List(r.Context(), args)
	if err != nil {
		app.Error(w, 503, "UNAVAILABLE", "Inbox unavailable")
		return
	}
	result := make([]json.RawMessage, len(data))
	for i, v := range data {
		result[i] = v
	}
	app.JSON(w, 200, result)
}
