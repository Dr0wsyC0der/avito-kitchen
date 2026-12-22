package main

import (
	"context"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/transport"
)

func main() { app.Run("api", start) }
func start(ctx context.Context) error {
	pool, err := storage.Open(ctx, app.Env("DATABASE_URL", ""))
	if err != nil {
		return err
	}
	defer pool.Close()
	mux, err := transport.New(pool)
	if err != nil {
		return err
	}
	return app.Serve(ctx, mux, pool.Ping)
}
