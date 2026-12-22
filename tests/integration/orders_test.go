//go:build integration

package integration

import (
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

const leaf = "10000000-0000-4000-8000-000000000001"
const bun = "30000000-0000-4000-8000-000000000002"

func cart() order.Basket {
	return order.Basket{Venue: leaf, Address: "demo", Items: []order.Choice{{ID: bun, Price: 9000, Quantity: 1}}}
}
func TestReplay(t *testing.T) {
	pool := database(t)
	ctx := t.Context()
	s := kitchen.New(pool, time.Minute, "test")
	type answer struct {
		v   kitchen.Receipt
		err error
	}
	results := make(chan answer, 12)
	for range cap(results) {
		go func() { v, err := s.Create(ctx, cart(), "key"); results <- answer{v, err} }()
	}
	first := <-results
	require.NoError(t, first.err)
	for range cap(results) - 1 {
		r := <-results
		require.NoError(t, r.err)
		require.Equal(t, first.v, r.v)
	}
	b := cart()
	b.Address = "changed"
	_, err := s.Create(ctx, b, "key")
	require.ErrorIs(t, err, order.Conflict)
	_, err = s.Get(ctx, first.v.ID, order.Action{Actor: "guest", Token: "key"})
	require.ErrorIs(t, err, order.Forbidden)
	v, err := s.Move(ctx, first.v.ID, order.Action{Actor: "guest", Token: first.v.Token, Target: "CANCELLED"})
	require.NoError(t, err)
	require.Len(t, v.History, 2)
	r, err := s.Create(ctx, cart(), "key")
	require.NoError(t, err)
	require.Equal(t, first.v, r)
}
