package main

import (
	"context"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/app"
	"net/http"
)

func main()                           { app.Run("api", start) }
func start(ctx context.Context) error { return app.Serve(ctx, http.NewServeMux(), nil) }
