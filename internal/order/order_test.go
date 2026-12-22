package order

import (
	"github.com/stretchr/testify/require"
	"math"
	"testing"
	"time"
)

func TestBasket(t *testing.T) {
	b, err := (Basket{Items: []Choice{{"b", 1, 10}, {"a", 2, 3}, {"b", 3, 10}}}).Normalize()
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, b.IDs())
	stock := int32(4)
	items := []Product{{ID: "a", Price: 3}, {ID: "b", Price: 10, Stock: &stock}}
	q, err := b.Price(items)
	require.NoError(t, err)
	require.EqualValues(t, 46, q.Total)
	for _, tc := range []struct {
		p   Product
		err Fault
	}{
		{Product{ID: "b", Price: 11}, Changed}, {Product{ID: "b", Stopped: true}, Stopped}, {Product{ID: "b", Stock: &stock, Reserved: 1, Price: 10}, Insufficient}, {Product{ID: "x"}, Missing},
	} {
		_, err = b.Price([]Product{items[0], tc.p})
		require.ErrorIs(t, err, tc.err)
	}
	_, err = b.Price(nil)
	require.ErrorIs(t, err, Missing)
	for _, bad := range [][]Choice{nil, {{"a", 0, 1}}, {{"a", -1, 1}}, {{"a", 1, 0}}, {{"a", 1, 3}, {"a", 1, 2}}, {{"a", 1000, 1}, {"a", 1, 1}}} {
		_, err := (Basket{Items: bad}).Normalize()
		require.ErrorIs(t, err, Invalid)
	}
	_, err = (Basket{Items: []Choice{{"a", 2, math.MaxInt64}}}).Price([]Product{{ID: "a", Price: math.MaxInt64}})
	require.ErrorIs(t, err, Invalid)
}
func TestTransitionMatrix(t *testing.T) {
	deadline := time.Now()
	for _, tc := range []struct {
		from, to, actor, reason string
		late                    bool
		want                    error
	}{
		{"CREATED", "ACCEPTED", "partner", "", false, nil}, {"CREATED", "REJECTED", "partner", "sold out", false, nil},
		{"CREATED", "REJECTED", "partner", "", false, Transition}, {"CREATED", "CANCELLED", "guest", "", false, nil},
		{"CREATED", "ACCEPTED", "partner", "", true, Expired}, {"CREATED", "TIMED_OUT", "worker", "", true, nil},
		{"CREATED", "TIMED_OUT", "worker", "", false, Transition}, {"ACCEPTED", "COOKING", "partner", "", true, nil},
		{"COOKING", "READY", "partner", "", false, nil}, {"READY", "IN_DELIVERY", "partner", "", false, nil},
		{"IN_DELIVERY", "DELIVERED", "partner", "", false, nil}, {"DELIVERED", "ACCEPTED", "partner", "", false, Transition},
		{"CANCELLED", "ACCEPTED", "partner", "", false, Transition}, {"ACCEPTED", "CANCELLED", "guest", "", false, Transition},
	} {
		now := deadline
		if !tc.late {
			now = now.Add(-time.Second)
		}
		require.ErrorIs(t, (Action{Actor: tc.actor, Target: tc.to, Reason: tc.reason}).Check(tc.from, deadline, now), tc.want)
	}
}
