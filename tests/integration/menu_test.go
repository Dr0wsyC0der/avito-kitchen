//go:build integration

package integration

import (
	"context"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/metrics"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/outbox"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMenuAndRollback(t *testing.T) {
	pool := database(t)
	ctx := metrics.Attach(t.Context(), metrics.New())
	s := kitchen.New(pool, time.Minute, "test")
	b := cart()
	q, err := s.Preview(ctx, b)
	require.NoError(t, err)
	require.EqualValues(t, 9000, q.Total)
	b.Venue = "10000000-0000-4000-8000-000000000003"
	_, err = s.Preview(ctx, b)
	require.ErrorIs(t, err, order.Closed)
	b = cart()
	b.Items = append(b.Items, order.Choice{ID: "30000000-0000-4000-8000-000000000005", Quantity: 1, Price: 6000})
	_, err = s.Create(ctx, b, "bad")
	require.ErrorIs(t, err, order.Missing)
	r, err := s.Create(ctx, cart(), "one")
	require.NoError(t, err)
	stock := int32(2)
	listing := kitchen.Listing{Name: "new", ExternalID: "bun", Category: "bread", Price: 123, Stock: &stock}
	require.ErrorIs(t, s.Sync(ctx, leaf, []kitchen.Listing{listing, listing}), order.Invalid)
	_, err = s.Preview(ctx, cart())
	require.NoError(t, err)
	require.NoError(t, s.Sync(ctx, leaf, []kitchen.Listing{listing}))
	_, err = s.Create(ctx, cart(), "two")
	require.ErrorIs(t, err, order.Changed)
	stop := true
	require.NoError(t, s.Edit(ctx, leaf, bun, nil, &stop))
	_, err = s.Create(ctx, cart(), "two")
	require.ErrorIs(t, err, order.Stopped)
	stop = false
	price := int64(9000)
	require.NoError(t, s.Edit(ctx, leaf, bun, &price, &stop))
	_, err = s.Create(ctx, cart(), "two")
	require.NoError(t, err)
	_, err = s.Create(ctx, cart(), "three")
	require.ErrorIs(t, err, order.Insufficient)
	_, err = s.Get(ctx, bun, order.Action{Actor: "guest"})
	require.ErrorIs(t, err, pgx.ErrNoRows)
	for _, target := range []string{"ACCEPTED", "COOKING", "READY", "IN_DELIVERY", "DELIVERED"} {
		v, err := s.Move(ctx, r.ID, order.Action{Actor: "partner", Target: target, Owner: leaf})
		require.NoError(t, err)
		require.Equal(t, "Булочка", v.Items[0].Name)
		require.EqualValues(t, 9000, v.Total)
	}
}
func TestRetryAgainstUnavailableRestaurant(t *testing.T) {
	pool := database(t)
	ctx := metrics.Attach(t.Context(), metrics.New())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	_, err := pool.Exec(ctx, "UPDATE restaurants SET webhook_url=$1 WHERE id=$2", srv.URL, leaf)
	require.NoError(t, err)
	s := kitchen.New(pool, time.Minute, "test")
	r, err := s.Create(ctx, cart(), "down")
	require.NoError(t, err)
	worker := outbox.New(pool, map[string]string{leaf: "test"})
	worker.Tick(ctx)
	var state, last string
	require.NoError(t, pool.QueryRow(ctx, "SELECT state,last_error FROM outbox_events WHERE next_attempt_at>occurred_at").Scan(&state, &last))
	require.Equal(t, "pending", state)
	require.Contains(t, last, "503")
	_, err = s.Move(ctx, r.ID, order.Action{Actor: "guest", Target: "CANCELLED", Token: r.Token})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE outbox_events SET attempts=7,next_attempt_at=now()")
	require.NoError(t, err)
	worker.Tick(ctx)
	rows, err := pool.Query(ctx, "SELECT state FROM outbox_events ORDER BY version")
	require.NoError(t, err)
	states, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.Equal(t, []string{"sent", "dead"}, states)
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	worker.Run(stopped)
}
