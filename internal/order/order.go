package order

import (
	"math"
	"sort"
	"strings"
	"time"
)

type Fault string

func (f Fault) Error() string { return string(f) }

const (
	Invalid      Fault = "INVALID_CART"
	Closed       Fault = "CLOSED"
	Missing      Fault = "UNKNOWN_ITEM"
	Stopped      Fault = "STOPPED"
	Insufficient Fault = "INSUFFICIENT_STOCK"
	Changed      Fault = "PRICE_CHANGED"
	Conflict     Fault = "IDEMPOTENCY_CONFLICT"
	Forbidden    Fault = "FORBIDDEN"
	Transition   Fault = "INVALID_TRANSITION"
	Expired      Fault = "DEADLINE_EXCEEDED"
)

type Choice struct {
	ID       string
	Quantity int32
	Price    int64
}
type Basket struct {
	Venue   string
	Address string
	Items   []Choice
}
type Product struct {
	ID, Name, ExternalID string
	Price                int64
	Stock                *int32
	Reserved             int32
	Stopped              bool
}
type Line struct {
	ID         string `json:"item_id"`
	Name       string `json:"name"`
	ExternalID string `json:"external_id"`
	Price      int64  `json:"price"`
	Quantity   int32  `json:"quantity"`
	Limited    bool   `json:"-"`
}
type Quote struct {
	Total int64  `json:"total"`
	Items []Line `json:"items"`
}

func (b Basket) Normalize() (Basket, error) {
	if len(b.Items) == 0 || len(b.Items) > 100 {
		return Basket{}, Invalid
	}
	merged := make(map[string]Choice)
	for _, v := range b.Items {
		old := merged[v.ID]
		if v.Quantity <= 0 || v.Quantity > 1000-old.Quantity || v.Price <= 0 || old.Quantity != 0 && old.Price != v.Price {
			return Basket{}, Invalid
		}
		v.Quantity += old.Quantity
		merged[v.ID] = v
	}
	b.Items = make([]Choice, 0, len(merged))
	for _, v := range merged {
		b.Items = append(b.Items, v)
	}
	sort.Slice(b.Items, func(i, j int) bool { return b.Items[i].ID < b.Items[j].ID })
	return b, nil
}
func (b Basket) IDs() []string {
	ids := make([]string, len(b.Items))
	for i, v := range b.Items {
		ids[i] = v.ID
	}
	return ids
}
func (b Basket) Price(products []Product) (Quote, error) {
	var q Quote
	if len(products) != len(b.Items) {
		return Quote{}, Missing
	}
	for i, item := range b.Items {
		p := products[i]
		switch {
		case p.ID != item.ID:
			return Quote{}, Missing
		case p.Stopped:
			return Quote{}, Stopped
		case p.Price != item.Price:
			return Quote{}, Changed
		case p.Stock != nil && *p.Stock-p.Reserved < item.Quantity:
			return Quote{}, Insufficient
		case item.Quantity <= 0 || p.Price <= 0 || p.Price > (math.MaxInt64-q.Total)/int64(item.Quantity):
			return Quote{}, Invalid
		}
		q.Total += p.Price * int64(item.Quantity)
		q.Items = append(q.Items, Line{p.ID, p.Name, p.ExternalID, p.Price, item.Quantity, p.Stock != nil})
	}
	return q, nil
}

type Action struct{ Actor, Owner, Target, Reason, Token string }

func (a Action) Check(from string, deadline, now time.Time) error {
	if from == "CREATED" {
		if !now.Before(deadline) {
			if a.Actor == "worker" && a.Target == "TIMED_OUT" {
				return nil
			}
			return Expired
		}
		if a.Actor == "guest" && a.Target == "CANCELLED" {
			return nil
		}
		if a.Actor == "partner" && (a.Target == "ACCEPTED" || a.Target == "REJECTED" && strings.TrimSpace(a.Reason) != "") {
			return nil
		}
		return Transition
	}
	next := map[string]string{"ACCEPTED": "COOKING", "COOKING": "READY", "READY": "IN_DELIVERY", "IN_DELIVERY": "DELIVERED"}
	if target, ok := next[from]; ok && a.Actor == "partner" && a.Target == target {
		return nil
	}
	return Transition
}
