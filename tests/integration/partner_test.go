//go:build integration

package integration

import (
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/transport"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPartner(t *testing.T) {
	pool := database(t)
	ctx := t.Context()
	s := kitchen.New(pool, time.Minute, "test")
	mux, err := transport.New(pool)
	require.NoError(t, err)
	other, err := s.Owner(ctx, "demo-shop")
	require.NoError(t, err)
	r, err := s.Create(ctx, cart(), "one")
	require.NoError(t, err)
	for key, code := range map[string]int{"demo-shop": 404, "invalid": 401, "demo-leaf": 200} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/partner/orders/"+r.ID, nil)
		req.Header.Set("X-API-Key", key)
		mux.ServeHTTP(w, req)
		require.Equal(t, code, w.Code, w.Body.String())
	}
	_, err = s.Move(ctx, r.ID, order.Action{Actor: "partner", Owner: other, Target: "ACCEPTED"})
	require.ErrorIs(t, err, pgx.ErrNoRows)
	zero := int32(0)
	require.ErrorIs(t, s.Stock(ctx, other, bun, &zero), pgx.ErrNoRows)
	require.ErrorIs(t, s.Stock(ctx, leaf, bun, &zero), order.Insufficient)
	_, err = s.Move(ctx, r.ID, order.Action{Actor: "guest", Target: "CANCELLED", Token: r.Token})
	require.NoError(t, err)
	done := make(chan error, 2)
	go func() { done <- s.Stock(ctx, leaf, bun, &zero) }()
	go func() { _, err := s.Create(ctx, cart(), "two"); done <- err }()
	a, b := <-done, <-done
	if a == nil {
		require.ErrorIs(t, b, order.Insufficient)
	} else {
		require.ErrorIs(t, a, order.Insufficient)
		require.NoError(t, b)
	}
	list, err := s.Queue(ctx, leaf, "CANCELLED", 10, 0)
	require.NoError(t, err)
	require.Len(t, list, 1)
}
