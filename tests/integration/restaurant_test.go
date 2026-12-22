//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/outbox"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/restaurant"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/webhook"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestInbox(t *testing.T) {
	pool := database(t)
	ctx := t.Context()
	script, err := os.ReadFile("../../migrations/restaurant/000001_inbox.up.sql")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, string(script))
	require.NoError(t, err)
	mux, err := restaurant.New(pool, restaurant.Config{URL: "http://example.invalid", Partner: "demo", Staff: "staff", Secret: "test"})
	require.NoError(t, err)
	v := kitchen.Ticket{ID: uuid.NewString(), Venue: leaf, Address: "demo", Deadline: time.Now(), Created: time.Now(), Quote: order.Quote{Total: 9000, Items: []order.Line{{ID: bun, Name: "bun", ExternalID: "bun", Quantity: 1, Price: 9000}}}, History: []kitchen.Change{}}
	send := func(id, status string, version int32, key string, want int) {
		v.Status = status
		v.Version = version
		raw, err := json.Marshal(outbox.Event{ID: id, Type: status, Version: version, At: time.Now(), Order: v})
		require.NoError(t, err)
		req := httptest.NewRequest("POST", "/webhooks/orders", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Signature", webhook.Sign(key, raw))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		require.Equal(t, want, w.Code, w.Body.String())
	}
	id := uuid.NewString()
	send(id, "CANCELLED", 2, "wrong", 401)
	send(id, "CANCELLED", 2, "test", 204)
	send(id, "CANCELLED", 2, "test", 204)
	send(uuid.NewString(), "CREATED", 1, "test", 204)
	var status string
	var n int
	require.NoError(t, pool.QueryRow(ctx, "SELECT status,(SELECT count(*) FROM inbox) FROM tickets").Scan(&status, &n))
	require.Equal(t, 2, n)
	require.Equal(t, "CANCELLED", status)
}
