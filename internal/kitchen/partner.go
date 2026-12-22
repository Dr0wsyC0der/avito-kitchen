package kitchen

import (
	"context"
	"errors"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen/db"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Store) Owner(ctx context.Context, key string) (string, error) {
	return db.New(s.pool).Owner(ctx, digest(key))
}
func (s *Store) Queue(ctx context.Context, owner, filter string, limit, offset int32) ([]Ticket, error) {
	q := db.New(s.pool)
	rows, err := q.Queue(ctx, db.QueueParams{RestaurantID: owner, Filter: filter, Amount: limit, Skip: offset})
	if err != nil {
		return nil, err
	}
	return tickets(ctx, q, rows)
}
func mutation(count int64, err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23514" {
		return order.Insufficient
	}
	if err == nil && count == 0 {
		return pgx.ErrNoRows
	}
	return err
}
func (s *Store) Stock(ctx context.Context, owner, id string, stock *int32) error {
	return mutation(db.New(s.pool).SetStock(ctx, db.SetStockParams{ID: id, RestaurantID: owner, StockQuantity: stock}))
}
func (s *Store) Edit(ctx context.Context, owner, id string, price *int64, stopped *bool) error {
	return mutation(db.New(s.pool).EditItem(ctx, db.EditItemParams{ID: id, RestaurantID: owner, Price: price, Stopped: stopped}))
}

type Listing struct {
	Category, ExternalID, Name string
	Price                      int64
	Stock                      *int32
	Stopped                    bool
}

func (s *Store) Sync(ctx context.Context, owner string, items []Listing) error {
	return storage.Within(ctx, s.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// Пакетная замена цен и физических остатков сериализуется с оформлением у этого заведения.
		if err := q.LockVenue(ctx, owner); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, v := range items {
			if seen[v.ExternalID] {
				return order.Invalid
			}
			seen[v.ExternalID] = true
			category, err := q.Category(ctx, db.CategoryParams{RestaurantID: owner, Name: v.Category})
			if err != nil {
				return err
			}
			err = q.PutItem(ctx, db.PutItemParams{RestaurantID: owner, CategoryID: category, ExternalID: v.ExternalID, Name: v.Name, Price: v.Price, StockQuantity: v.Stock, Stopped: v.Stopped})
			if err != nil {
				return mutation(0, err)
			}
		}
		return nil
	})
}
