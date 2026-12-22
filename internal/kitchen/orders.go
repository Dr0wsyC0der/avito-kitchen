package kitchen

import (
	"context"
	"crypto/subtle"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen/db"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/metrics"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
	"github.com/jackc/pgx/v5"
	"time"
)

type Change struct {
	Status string    `json:"status"`
	Actor  string    `json:"actor"`
	At     time.Time `json:"changed_at"`
}
type Ticket struct {
	ID       string    `json:"id"`
	Venue    string    `json:"restaurant_id"`
	Status   string    `json:"status"`
	Version  int32     `json:"version"`
	Address  string    `json:"address"`
	Reason   string    `json:"reason"`
	Created  time.Time `json:"created_at"`
	Deadline time.Time `json:"deadline"`
	order.Quote
	History []Change `json:"history"`
}

func tickets(ctx context.Context, q *db.Queries, rows []db.Order) ([]Ticket, error) {
	ids := make([]string, len(rows))
	list := make([]Ticket, len(rows))
	index := make(map[string]*Ticket, len(rows))
	for i, v := range rows {
		ids[i] = v.ID
		list[i] = Ticket{ID: v.ID, Venue: v.RestaurantID, Status: v.Status, Version: v.Version, Address: v.Address, Reason: v.Reason, Created: v.CreatedAt, Deadline: v.Deadline, Quote: order.Quote{Total: v.Total}}
		index[v.ID] = &list[i]
	}
	lines, err := q.Lines(ctx, ids)
	if err != nil {
		return nil, err
	}
	changes, err := q.Changes(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, v := range lines {
		t := index[v.OrderID]
		t.Items = append(t.Items, order.Line{ID: v.ItemID, Name: v.Name, ExternalID: v.ExternalID, Price: v.Price, Quantity: v.Quantity, Limited: v.Limited})
	}
	for _, v := range changes {
		t := index[v.OrderID]
		if v.Version <= t.Version {
			t.History = append(t.History, Change{v.Status, v.Actor, v.ChangedAt})
		}
	}
	return list, nil
}
func ticket(ctx context.Context, q *db.Queries, row db.Order) (Ticket, error) {
	list, err := tickets(ctx, q, []db.Order{row})
	if err != nil {
		return Ticket{}, err
	}
	return list[0], nil
}
func authorize(row db.Order, a order.Action) error {
	switch a.Actor {
	case "guest":
		if subtle.ConstantTimeCompare(row.GuestDigest, digest(a.Token)) != 1 {
			return order.Forbidden
		}
	case "partner":
		if row.RestaurantID != a.Owner {
			return pgx.ErrNoRows
		}
	case "worker":
	default:
		return order.Forbidden
	}
	return nil
}
func (s *Store) Get(ctx context.Context, id string, a order.Action) (Ticket, error) {
	q := db.New(s.pool)
	row, err := q.FindOrder(ctx, id)
	if err != nil {
		return Ticket{}, err
	}
	if err = authorize(row, a); err != nil {
		return Ticket{}, err
	}
	return ticket(ctx, q, row)
}
func record(ctx context.Context, q *db.Queries, row db.Order, actor string) error {
	return q.Record(ctx, db.RecordParams{OrderID: row.ID, Version: row.Version, Status: row.Status, Actor: actor})
}
func (s *Store) Move(ctx context.Context, id string, a order.Action) (Ticket, error) {
	var result Ticket
	err := storage.Within(ctx, s.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.LockOrder(ctx, id)
		if err != nil {
			return err
		}
		if err = authorize(row, a); err != nil {
			return err
		}
		// Время проверяется после ожидания блокировки, а не в момент начала транзакции.
		now, err := q.Now(ctx)
		if err != nil {
			return err
		}
		if err = a.Check(row.Status, row.Deadline, now); err != nil {
			return err
		}
		if row.Status == "CREATED" {
			if err = q.Settle(ctx, db.SettleParams{OrderID: id, Purchased: a.Target == "ACCEPTED"}); err != nil {
				return err
			}
		}
		row, err = q.UpdateOrder(ctx, db.UpdateOrderParams{ID: id, Status: a.Target, Reason: a.Reason, Version: row.Version})
		if err != nil {
			return err
		}
		if err = record(ctx, q, row, a.Actor); err != nil {
			return err
		}
		result, err = ticket(ctx, q, row)
		return err
	})
	if m := metrics.From(ctx); m != nil && err == nil {
		m.Orders.WithLabelValues(result.Status).Inc()
		if result.Status == "ACCEPTED" {
			m.Confirmation.Observe(result.History[len(result.History)-1].At.Sub(result.Created).Seconds())
		}
	}
	return result, err
}
