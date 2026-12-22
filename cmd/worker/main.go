package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/outbox"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
	"net/http"
)

func main() { app.Run("worker", start) }
func start(ctx context.Context) error {
	pool, err := storage.Open(ctx, app.Env("DATABASE_URL", ""))
	if err != nil {
		return err
	}
	defer pool.Close()
	var secrets map[string]string
	if json.Unmarshal([]byte(app.Env("WEBHOOK_KEYS", "{}")), &secrets) != nil || len(secrets) == 0 {
		return errors.New("invalid WEBHOOK_KEYS")
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	go func() { defer close(done); outbox.New(pool, secrets).Run(ctx) }()
	err = app.Serve(ctx, http.NewServeMux(), pool.Ping)
	stop()
	<-done
	return err
}
