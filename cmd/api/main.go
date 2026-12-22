package main

import (
	"context"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
	"net/http"
)

func main() { app.Run("api", start) }
func start(ctx context.Context) error {
	pool, err := storage.Open(ctx, app.Env("DATABASE_URL", ""))
	if err != nil {
		return err
	}
	defer pool.Close()
	return app.Serve(ctx, http.NewServeMux(), pool.Ping)
}
