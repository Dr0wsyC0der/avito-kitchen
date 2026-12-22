//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type bench struct {
	t          *testing.T
	api, staff string
}

func setup(t *testing.T) bench {
	if !strings.HasPrefix(os.Getenv("COMPOSE_PROJECT_NAME"), "avk-e2e-") {
		t.Fatal("use make test-e2e")
	}
	return bench{t, "http://127.0.0.1:" + os.Getenv("API_PORT") + "/api/v1", "http://127.0.0.1:" + os.Getenv("RESTAURANT_PORT")}
}
func (b bench) call(method, url, body, key string, code int) string {
	b.t.Helper()
	req, err := http.NewRequestWithContext(b.t.Context(), method, url, strings.NewReader(body))
	require.NoError(b.t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.HasPrefix(url, b.staff) {
		req.Header.Set("X-Staff-Key", "demo-staff")
	} else if method == "POST" && strings.HasSuffix(url, "/orders") {
		req.Header.Set("Idempotency-Key", key)
	} else if key != "" {
		req.Header.Set("X-Order-Token", key)
	}
	res, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	require.NoError(b.t, err)
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	require.NoError(b.t, err)
	require.Equal(b.t, code, res.StatusCode, url+" "+string(data))
	return string(data)
}

const venue = "10000000-0000-4000-8000-000000000001"
const checkout = `{"restaurant_id":"10000000-0000-4000-8000-000000000001","items":[{"item_id":"30000000-0000-4000-8000-000000000001","price":15000,"quantity":1}],"address":"demo"}`

type receipt struct {
	ID    string `json:"order_id"`
	Token string
}

func (b bench) create() receipt {
	key := uuid.NewString()
	raw := b.call("POST", b.api+"/orders", checkout, key, 201)
	require.JSONEq(b.t, raw, b.call("POST", b.api+"/orders", checkout, key, 201))
	var v receipt
	require.NoError(b.t, json.Unmarshal([]byte(raw), &v))
	require.NotEmpty(b.t, v.Token)
	return v
}
func (b bench) wait(v receipt, want string, staff bool) {
	poll(b.t, func() bool {
		if staff {
			var list []struct{ ID, Status string }
			require.NoError(b.t, json.Unmarshal([]byte(b.call("GET", b.staff+"/orders?status="+want, "", "", 200)), &list))
			for _, r := range list {
				if r.ID == v.ID && r.Status == want {
					return true
				}
			}
			return false
		}
		var r struct{ Status string }
		require.NoError(b.t, json.Unmarshal([]byte(b.call("GET", b.api+"/orders/"+v.ID, "", v.Token, 200)), &r))
		return r.Status == want
	}, 30*time.Second, 150*time.Millisecond)
}
func TestManual(t *testing.T) {
	b := setup(t)
	require.Contains(t, b.call("GET", b.api+"/restaurants", "", "", 200), venue)
	require.Contains(t, b.call("GET", b.api+"/restaurants/"+venue+"/menu", "", "", 200), "tea")
	require.Contains(t, b.call("POST", b.api+"/orders", strings.Replace(checkout, "15000", "100", 1), uuid.NewString(), 409), "PRICE_CHANGED")
	require.Contains(t, b.call("POST", b.api+"/orders", strings.ReplaceAll(strings.Replace(checkout, "000001\",\"price", "000004\",\"price", 1), "15000", "50000"), uuid.NewString(), 409), "INSUFFICIENT_STOCK")
	v := b.create()
	b.wait(v, "CREATED", true)
	b.call("POST", b.staff+"/orders/"+v.ID+"/reject", `{"reason":"closed"}`, "", 200)
	b.wait(v, "REJECTED", false)
	v = b.create()
	b.call("POST", b.api+"/orders/"+v.ID+"/cancel", "", v.Token, 200)
	b.wait(v, "CANCELLED", true)
	v = b.create()
	b.wait(v, "TIMED_OUT", false)
	b.wait(v, "TIMED_OUT", true)
}
func TestOutage(t *testing.T) {
	b := setup(t)
	compose := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), "docker", append([]string{"compose"}, args...)...)
		data, err := cmd.CombinedOutput()
		require.NoError(t, err, string(data))
		return string(data)
	}
	compose("stop", "restaurant")
	v := b.create()
	poll(t, func() bool {
		return strings.Contains(compose("logs", "worker"), v.ID)
	}, 4*time.Second, 300*time.Millisecond)
	compose("up", "-d", "--wait", "--no-deps", "restaurant")
	b.wait(v, "CREATED", true)
	b.call("POST", b.api+"/orders/"+v.ID+"/cancel", "", v.Token, 200)
}
func TestSimulator(t *testing.T) {
	b := setup(t)
	v := b.create()
	b.wait(v, "DELIVERED", false)
	b.wait(v, "DELIVERED", true)
	var r struct{ History []struct{ Status string } }
	require.NoError(t, json.Unmarshal([]byte(b.call("GET", b.api+"/orders/"+v.ID, "", v.Token, 200)), &r))
	require.Equal(t, "[{CREATED} {ACCEPTED} {COOKING} {READY} {IN_DELIVERY} {DELIVERED}]", fmt.Sprint(r.History))
}
func poll(t *testing.T, condition func() bool, timeout, interval time.Duration) {
	t.Helper()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for !condition() {
		select {
		case <-deadline.C:
			t.Fatal("poll deadline exceeded")
		case <-tick.C:
		}
	}
}
