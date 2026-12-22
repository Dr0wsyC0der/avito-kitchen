package kitchen

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen/db"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/metrics"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/order"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type Store struct {
	pool   *pgxpool.Pool
	ttl    time.Duration
	secret string
}

func New(pool *pgxpool.Pool, ttl time.Duration, secret string) *Store {
	return &Store{pool, ttl, secret}
}

type Receipt struct {
	ID    string `json:"order_id"`
	Token string `json:"token"`
	Total int64  `json:"total"`
}

func digest(text string) []byte { sum := sha256.Sum256([]byte(text)); return sum[:] }

func (s *Store) Preview(ctx context.Context, b order.Basket) (order.Quote, error) {
	b, err := b.Normalize()
	if err != nil {
		return order.Quote{}, err
	}
	var quote order.Quote
	err = storage.Within(ctx, s.pool, func(tx pgx.Tx) error {
		result, err := price(ctx, db.New(tx), b)
		quote = result
		return err
	})
	return quote, err
}

func price(ctx context.Context, q *db.Queries, b order.Basket) (order.Quote, error) {
	open, err := q.OpenVenue(ctx, b.Venue)
	if err != nil {
		return order.Quote{}, err
	}
	if !open {
		return order.Quote{}, order.Closed
	}
	// Порядок UUID одинаков для всех корзин, поэтому встречные заказы не запирают друг друга.
	items, err := q.LockItems(ctx, db.LockItemsParams{RestaurantID: b.Venue, Ids: b.IDs()})
	if err != nil {
		return order.Quote{}, err
	}
	products := make([]order.Product, len(items))
	for i, v := range items {
		products[i] = order.Product{ID: v.ID, Name: v.Name, ExternalID: v.ExternalID, Price: v.Price, Stock: v.StockQuantity, Reserved: v.ReservedQuantity, Stopped: v.Stopped}
	}
	return b.Price(products)
}

func (s *Store) Create(ctx context.Context, b order.Basket, key string) (Receipt, error) {
	b, err := b.Normalize()
	if err != nil {
		return Receipt{}, err
	}
	body, err := json.Marshal(b)
	if err != nil {
		return Receipt{}, err
	}
	// В базе нет ни исходного ключа повтора, ни открытого гостевого токена.
	block, err := aes.NewCipher(digest(s.secret + "\x00" + key))
	if err != nil {
		return Receipt{}, err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return Receipt{}, err
	}
	hash := digest(string(body))
	var result Receipt
	created := false
	err = storage.Within(ctx, s.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// Блокировка действует до конца транзакции, включая случай ещё не созданной строки.
		if err := q.LockKey(ctx, key); err != nil {
			return err
		}
		old, err := q.Replay(ctx, digest(key))
		if err == nil {
			if subtle.ConstantTimeCompare(old.PayloadHash, hash) != 1 {
				return order.Conflict
			}
			token, err := box.Open(nil, nil, old.SealedToken, hash)
			if err != nil {
				return err
			}
			result = Receipt{old.ID, string(token), old.Total}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		quote, err := price(ctx, q, b)
		if err != nil {
			return err
		}
		created = true
		result = Receipt{uuid.NewString(), rand.Text(), quote.Total}
		if err := s.insert(ctx, q, b, result, quote); err != nil {
			return err
		}
		return q.Remember(ctx, db.RememberParams{Digest: digest(key), PayloadHash: hash, OrderID: result.ID, SealedToken: box.Seal(nil, nil, []byte(result.Token), hash)})
	})
	if m := metrics.From(ctx); m != nil {
		if created && err == nil {
			m.Orders.WithLabelValues("CREATED").Inc()
		}
		if errors.Is(err, order.Insufficient) {
			m.Shortages.Inc()
		}
	}
	return result, err
}

func (s *Store) insert(ctx context.Context, q *db.Queries, b order.Basket, result Receipt, quote order.Quote) error {
	row, err := q.InsertOrder(ctx, db.InsertOrderParams{ID: result.ID, RestaurantID: b.Venue, GuestDigest: digest(result.Token), Address: b.Address, Total: result.Total, Ttl: s.ttl.Milliseconds()})
	if err != nil {
		return err
	}
	for _, v := range quote.Items {
		err = q.InsertLine(ctx, db.InsertLineParams{OrderID: row.ID, ItemID: v.ID, Name: v.Name, ExternalID: v.ExternalID, Price: v.Price, Quantity: v.Quantity, Limited: v.Limited})
		if err != nil {
			return err
		}
	}
	var expected int64
	for _, line := range quote.Items {
		if line.Limited {
			expected++
		}
	}
	count, err := q.Reserve(ctx, row.ID)
	if err != nil {
		return err
	}
	if count != expected {
		return order.Insufficient
	}
	return record(ctx, q, row, "guest")
}
