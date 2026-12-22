//go:build integration

package integration

import (
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen/db"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/outbox"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLeaseAndTimeout(t *testing.T) {
	pool := database(t)
	ctx := t.Context()
	s := kitchen.New(pool, time.Minute, "test")
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(204) }))
	defer server.Close()
	_, err := pool.Exec(ctx, "UPDATE restaurants SET webhook_url=$1 WHERE id=$2", server.URL, leaf)
	require.NoError(t, err)
	r, err := s.Create(ctx, cart(), "key")
	require.NoError(t, err)
	q := db.New(pool)
	old, err := q.Claim(ctx, 10)
	require.NoError(t, err)
	require.Len(t, old, 1)
	busy, err := q.Claim(ctx, 10)
	require.NoError(t, err)
	require.Empty(t, busy)
	_, err = pool.Exec(ctx, "UPDATE outbox_events SET locked_until=now()-interval '1 second'")
	require.NoError(t, err)
	run := func() {
		var group sync.WaitGroup
		for range 2 {
			group.Go(func() { outbox.New(pool, map[string]string{leaf: "secret"}).Tick(ctx) })
		}
		group.Wait()
	}
	run()
	n, err := q.Finish(ctx, db.FinishParams{ID: old[0].ID, Lease: old[0].Lease, State: "dead"})
	require.NoError(t, err)
	require.Zero(t, n)
	require.EqualValues(t, 1, hits.Load())
	_, err = pool.Exec(ctx, "UPDATE orders SET deadline=now()")
	require.NoError(t, err)
	_, err = s.Move(ctx, r.ID, order.Action{Owner: leaf, Actor: "partner", Target: "ACCEPTED"})
	require.ErrorIs(t, err, order.Expired)
	run()
	v, err := s.Get(ctx, r.ID, order.Action{Actor: "guest", Token: r.Token})
	require.NoError(t, err)
	require.Equal(t, "TIMED_OUT", v.Status)
	require.Len(t, v.History, 2)
	require.EqualValues(t, 2, hits.Load())
	var reserved int
	require.NoError(t, pool.QueryRow(ctx, "SELECT reserved_quantity FROM menu_items WHERE id=$1", bun).Scan(&reserved))
	require.Zero(t, reserved)
}
