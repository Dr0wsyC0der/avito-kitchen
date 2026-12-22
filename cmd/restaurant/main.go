package main

import (
	"context"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/restaurant"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
)

func main() { app.Run("restaurant", start) }
func start(ctx context.Context) error {
	pool, err := storage.Open(ctx, app.Env("DATABASE_URL", ""))
	if err != nil {
		return err
	}
	defer pool.Close()
	mux, err := restaurant.New(pool, restaurant.Config{URL: app.Env("PLATFORM_URL", "http://localhost:8080"), Partner: app.Env("PARTNER_KEY", ""), Staff: app.Env("STAFF_KEY", ""), Secret: app.Env("WEBHOOK_SECRET", "")})
	if err != nil {
		return err
	}
	return app.Serve(ctx, mux, pool.Ping)
}
