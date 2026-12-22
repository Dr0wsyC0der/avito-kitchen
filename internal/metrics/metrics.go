package metrics

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	p "github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"net/http"
)

type key struct{}
type Metrics struct {
	registry                              *p.Registry
	Requests, Orders                      *p.CounterVec
	Active, Depth, Age                    p.Gauge
	Errors, Attempts, Failures, Shortages p.Counter
	Response, Delivery, Confirmation      p.Histogram
}

func Attach(ctx context.Context, m *Metrics) context.Context { return context.WithValue(ctx, key{}, m) }
func From(ctx context.Context) *Metrics                      { m, _ := ctx.Value(key{}).(*Metrics); return m }
func New() *Metrics {
	r := p.NewRegistry()
	r.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	f := promauto.With(r)
	counter := func(name string) p.Counter { return f.NewCounter(p.CounterOpts{Name: name, Help: name}) }
	gauge := func(name string) p.Gauge { return f.NewGauge(p.GaugeOpts{Name: name, Help: name}) }
	hist := func(name string) p.Histogram {
		return f.NewHistogram(p.HistogramOpts{Name: name, Help: name, Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2, 5, 10, 30, 60, 300}})
	}
	return &Metrics{registry: r, Requests: f.NewCounterVec(p.CounterOpts{Name: "http_requests_total", Help: "Responses by HTTP status"}, []string{"code"}), Orders: f.NewCounterVec(p.CounterOpts{Name: "order_transitions_total", Help: "Committed order transitions"}, []string{"status"}),
		Active: gauge("http_active"), Depth: gauge("outbox_pending"), Age: gauge("outbox_oldest_seconds"),
		Errors: counter("http_errors_total"), Attempts: counter("webhook_attempts_total"), Failures: counter("webhook_errors_total"), Shortages: counter("stock_shortages_total"),
		Response: hist("http_duration_seconds"), Delivery: hist("webhook_delivery_seconds"), Confirmation: hist("order_confirmation_seconds")}
}
func (m *Metrics) Handler(pool *pgxpool.Pool) http.Handler {
	for name, read := range map[string]func(*pgxpool.Stat) int32{"pool_active": (*pgxpool.Stat).AcquiredConns, "pool_total": (*pgxpool.Stat).TotalConns, "pool_max": (*pgxpool.Stat).MaxConns} {
		m.registry.MustRegister(p.NewGaugeFunc(p.GaugeOpts{Name: name, Help: name}, func() float64 { return float64(read(pool.Stat())) }))
	}
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}
