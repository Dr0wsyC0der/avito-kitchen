package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/metrics"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func Env(key, fallback string) string {
	if s := os.Getenv(key); s != "" {
		return s
	}
	return fallback
}

func Run(service string, start func(context.Context) error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(Env("LOG_LEVEL", "INFO"))); err != nil {
		slog.Error("invalid log level")
		os.Exit(1)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})).With("service", service))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := start(metrics.Attach(ctx, metrics.New()))
	stop()
	if err != nil {
		slog.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

type response struct {
	http.ResponseWriter
	status int
}

func (r *response) WriteHeader(code int) { r.status = code; r.ResponseWriter.WriteHeader(code) }

func JSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Warn("write response failed")
	}
}
func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, map[string]string{"code": code, "message": message, "request_id": w.Header().Get("X-Request-ID")})
}
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		m := metrics.From(r.Context())
		if m != nil {
			m.Active.Inc()
			defer m.Active.Dec()
		}
		id := rand.Text()
		w.Header().Set("X-Request-ID", id)
		out := &response{w, 200}
		defer func() {
			if recover() != nil {
				Error(out, 500, "INTERNAL", "Internal error")
			}
			if m != nil {
				m.Requests.WithLabelValues(strconv.Itoa(out.status)).Inc()
				m.Response.Observe(time.Since(start).Seconds())
				if out.status >= 400 {
					m.Errors.Inc()
				}
			}
			slog.Info("request", "request_id", id, "method", r.Method, "path", r.URL.Path, "status", out.status, "duration", time.Since(start))
		}()
		r.Body = http.MaxBytesReader(out, r.Body, 1<<20)
		next.ServeHTTP(out, r)
	})
}
func Serve(ctx context.Context, mux *http.ServeMux, pool *pgxpool.Pool) error {
	m := metrics.From(ctx)
	mux.Handle("GET /metrics", m.Handler(pool))
	handler := Middleware(mux)
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		check, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if pool.Ping(check) != nil {
			Error(w, 503, "UNAVAILABLE", "Service unavailable")
			return
		}
		w.WriteHeader(200)
	})
	s := &http.Server{Addr: Env("HTTP_ADDR", ":8080"), Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(metrics.Attach(r.Context(), m)))
	}), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- s.ListenAndServe() }()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		return s.Shutdown(drain)
	}
}
