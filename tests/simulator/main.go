package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type config struct {
	url, key               string
	accept, cook, delivery time.Duration
	rate                   float64
	rng                    *rand.Rand
}

func settings() (config, error) {
	c := config{url: app.Env("RESTAURANT_URL", "http://restaurant:8080"), key: app.Env("STAFF_KEY", "demo-staff")}
	var err error
	for k, p := range map[string]*time.Duration{"ACCEPT": &c.accept, "COOKING": &c.cook, "DELIVERY": &c.delivery} {
		*p, err = time.ParseDuration(app.Env("SIMULATOR_"+k+"_DELAY", "200ms"))
		if err != nil || *p < 0 {
			return c, errors.New("invalid simulator delay")
		}
	}
	c.rate, err = strconv.ParseFloat(app.Env("SIMULATOR_REJECT_RATE", "0"), 64)
	if err != nil || c.rate < 0 || c.rate > 1 {
		return c, errors.New("invalid rejection rate")
	}
	seed, err := strconv.ParseUint(app.Env("SIMULATOR_SEED", "42"), 10, 64)
	if err != nil {
		return c, err
	}
	c.rng = rand.New(rand.NewPCG(seed, 1))
	return c, nil
}

type ticket struct{ ID, Status string }

func (c config) request(ctx context.Context, method, path, body string, target any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.url+"/orders"+path, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-Staff-Key", c.key)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 200 {
		return fmt.Errorf("staff response %d", res.StatusCode)
	}
	if target != nil {
		return json.NewDecoder(res.Body).Decode(target)
	}
	_, err = io.Copy(io.Discard, res.Body)
	return err
}
func (c config) action(t ticket) (string, string, string, time.Duration) {
	switch t.Status {
	case "CREATED":
		if c.rng.Float64() < c.rate {
			return "POST", "reject", `{"reason":"simulation"}`, c.accept
		}
		return "POST", "accept", "", c.accept
	case "ACCEPTED":
		return "PATCH", "status", `{"status":"COOKING"}`, 0
	case "COOKING":
		return "PATCH", "status", `{"status":"READY"}`, c.cook
	case "READY":
		return "PATCH", "status", `{"status":"IN_DELIVERY"}`, 0
	default:
		return "PATCH", "status", `{"status":"DELIVERED"}`, c.delivery
	}
}
func (c config) poll(ctx context.Context, since map[ticket]time.Time) {
	var group sync.WaitGroup
	slots := make(chan struct{}, 12)
	defer group.Wait()
	seen := map[ticket]bool{}
	for _, status := range []string{"IN_DELIVERY", "READY", "COOKING", "ACCEPTED", "CREATED"} {
		var list []ticket
		if err := c.request(ctx, "GET", "?limit=100&status="+status, "", &list); err != nil {
			slog.Warn("poll failed", "status", status)
			return
		}
		for _, t := range list {
			seen[t] = true
			if _, ok := since[t]; !ok {
				since[t] = time.Now()
			}
			method, path, body, delay := c.action(t)
			if time.Since(since[t]) < delay {
				continue
			}
			slots <- struct{}{}
			group.Go(func() {
				defer func() { <-slots }()
				if err := c.request(ctx, method, "/"+t.ID+"/"+path, body, nil); err != nil {
					slog.Warn("decision failed", "order_id", t.ID)
				}
			})
		}
	}
	for t := range since {
		if !seen[t] {
			delete(since, t)
		}
	}
}
func run(ctx context.Context) error {
	c, err := settings()
	if err != nil {
		return err
	}
	since := map[ticket]time.Time{}
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			poll, cancel := context.WithTimeout(ctx, 5*time.Second)
			c.poll(poll, since)
			cancel()
		}
	}
}
func main() { app.Run("simulator", run) }
