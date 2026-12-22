package outbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen/db"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/metrics"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/webhook"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"
)

const maxAttempts = 8
const batchSize = 16
const pollInterval = 250 * time.Millisecond

type Worker struct {
	q       *db.Queries
	store   *kitchen.Store
	client  *http.Client
	secrets map[string]string
}

func New(pool *pgxpool.Pool, secrets map[string]string) *Worker {
	return &Worker{q: db.New(pool), store: kitchen.New(pool, 0, ""), secrets: secrets, client: &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTimer(pollInterval)
	defer ticker.Stop()
	cleanup := time.NewTicker(time.Minute)
	defer cleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			delay := pollInterval
			// Полная партия указывает на возможный хвост очереди. Следующий захват
			// можно сделать сразу, сохраняя предел числа одновременных HTTP-запросов.
			if w.Tick(ctx) {
				delay = 0
			}
			ticker.Reset(delay)
		case <-cleanup.C:
			if err := w.q.CleanKeys(ctx); err != nil {
				slog.Error("key cleanup failed")
			}
			if err := w.q.CleanEvents(ctx); err != nil {
				slog.Error("event cleanup failed")
			}
		}
	}
}
func (w *Worker) Tick(ctx context.Context) bool {
	if m := metrics.From(ctx); m != nil {
		if d, err := w.q.Depth(ctx); err == nil {
			m.Depth.Set(float64(d.Pending))
			m.Age.Set(d.Age)
		}
	}
	ids, err := w.q.Due(ctx)
	if err != nil {
		slog.Error("deadline scan failed")
		return false
	}
	for _, id := range ids {
		_, err = w.store.Move(ctx, id, order.Action{Actor: "worker", Target: "TIMED_OUT"})
		if err != nil && !errors.Is(err, order.Transition) {
			slog.Warn("timeout failed", "order_id", id)
		}
	}
	events, err := w.q.Claim(ctx, batchSize)
	if err != nil {
		slog.Error("claim failed")
		return false
	}
	// Новые партии после остановки не берём. У уже выданной партии есть ограниченное время.
	drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	slots := make(chan struct{}, 8)
	var group sync.WaitGroup
	for _, event := range events {
		slots <- struct{}{}
		group.Go(func() { defer func() { <-slots }(); w.process(drain, event) })
	}
	group.Wait()
	return len(events) == batchSize
}
func retry(attempt int32) (string, time.Duration) {
	if attempt >= maxAttempts {
		return "dead", 0
	}
	base := time.Second << max(attempt-1, 0)
	return "pending", base + rand.N(base/2)
}
func (w *Worker) process(ctx context.Context, e db.OutboxEvent) {
	state, message, delay := "sent", "", time.Duration(0)
	if err := w.deliver(ctx, e); err != nil {
		state, delay = retry(e.Attempts)
		message = err.Error()
		slog.Warn("delivery failed", "event_id", e.ID, "order_id", e.OrderID, "attempt", e.Attempts, "reason", message)
	}
	n, err := w.q.Finish(ctx, db.FinishParams{ID: e.ID, Lease: e.Lease, State: state, LastError: message, DelayMs: delay.Milliseconds()})
	if err != nil || n != 1 {
		slog.Warn("event lease lost", "event_id", e.ID)
	}
}

type Event struct {
	ID      string         `json:"event_id"`
	Type    string         `json:"event_type"`
	Version int32          `json:"event_version"`
	At      time.Time      `json:"occurred_at"`
	Order   kitchen.Ticket `json:"order"`
}

func (w *Worker) deliver(ctx context.Context, e db.OutboxEvent) error {
	v, err := w.store.Get(ctx, e.OrderID, order.Action{Actor: "worker"})
	if err != nil {
		return errors.New("order unavailable")
	}
	// Новая версия имеет собственную запись outbox и полный снимок, старую можно пропустить.
	if v.Version > e.Version {
		return nil
	}
	venue, err := w.q.Venue(ctx, v.Venue)
	if err != nil {
		return errors.New("venue unavailable")
	}
	secret := w.secrets[v.Venue]
	if secret == "" {
		return errors.New("missing signing key")
	}
	data, err := json.Marshal(Event{e.ID, v.Status, v.Version, e.OccurredAt, v})
	if err != nil {
		return errors.New("encoding failed")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", venue.WebhookUrl, bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Signature", webhook.Sign(secret, data))
	m := metrics.From(ctx)
	if m != nil {
		m.Attempts.Inc()
	}
	res, err := w.client.Do(req)
	if err != nil {
		if m != nil {
			m.Failures.Inc()
		}
		return errors.New("endpoint unreachable")
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode/100 != 2 {
		if m != nil {
			m.Failures.Inc()
		}
		return fmt.Errorf("endpoint status %d", res.StatusCode)
	}
	if m != nil {
		m.Delivery.Observe(time.Since(e.OccurredAt).Seconds())
	}
	return nil
}
