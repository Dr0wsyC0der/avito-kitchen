//go:build integration

package integration

import (
	"errors"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/stretchr/testify/require"
	"strconv"
	"testing"
	"time"
)

func TestLastFive(t *testing.T) {
	pool := database(t)
	ctx := t.Context()
	s := kitchen.New(pool, time.Minute, "test")
	type result struct {
		r   kitchen.Receipt
		err error
	}
	start := make(chan struct{})
	done := make(chan result, 100)
	for i := range cap(done) {
		go func() { <-start; r, err := s.Create(ctx, cart(), strconv.Itoa(i)); done <- result{r, err} }()
	}
	close(start)
	var receipts []kitchen.Receipt
	for range cap(done) {
		v := <-done
		if v.err == nil {
			receipts = append(receipts, v.r)
		} else {
			require.ErrorIs(t, v.err, order.Insufficient)
		}
	}
	require.Len(t, receipts, 5)
	check := func(wantStock, wantReserved int) {
		t.Helper()
		var stock, reserved, count int
		require.NoError(t, pool.QueryRow(ctx, "SELECT stock_quantity,reserved_quantity,(SELECT count(*) FROM orders) FROM menu_items WHERE id=$1", bun).Scan(&stock, &reserved, &count))
		require.Equal(t, []int{wantStock, wantReserved, 5}, []int{stock, reserved, count})
	}
	check(5, 5)
	accept := order.Action{Actor: "partner", Owner: leaf, Target: "ACCEPTED"}
	_, err := s.Move(ctx, receipts[0].ID, accept)
	require.NoError(t, err)
	_, err = s.Move(ctx, receipts[0].ID, accept)
	require.ErrorIs(t, err, order.Transition)
	check(4, 4)
	reject := order.Action{Actor: "partner", Owner: leaf, Target: "REJECTED", Reason: "closed"}
	_, err = s.Move(ctx, receipts[1].ID, reject)
	require.NoError(t, err)
	check(4, 3)
	r := receipts[2]
	out := make(chan error, 2)
	for _, a := range []order.Action{accept, {Actor: "guest", Target: "CANCELLED", Token: r.Token}} {
		go func() { _, err := s.Move(ctx, r.ID, a); out <- err }()
	}
	e1, e2 := <-out, <-out
	require.True(t, e1 == nil && errors.Is(e2, order.Transition) || e2 == nil && errors.Is(e1, order.Transition))
	current, err := s.Get(ctx, r.ID, accept)
	require.NoError(t, err)
	if current.Status == "ACCEPTED" {
		check(3, 2)
	} else {
		check(4, 2)
	}
}
