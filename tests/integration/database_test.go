//go:build integration

package integration

import (
	"errors"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/kitchen/db"
	"github.com/Dr0wsyC0der/avito-kitchen/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"os"
	"testing"
)

func database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := t.Context()
	container, err := postgres.Run(ctx, "postgres:17-alpine", postgres.WithDatabase("kitchen"), postgres.WithUsername("test"), postgres.WithPassword("test"), postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	pool, err := storage.Open(ctx, url)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	for _, file := range []string{"migrations/kitchen/000001_platform.up.sql", "migrations/kitchen/000001_platform.down.sql", "migrations/kitchen/000001_platform.up.sql", "migrations/kitchen/000002_replay.up.sql", "deployments/seed.sql", "deployments/seed.sql"} {
		data, err := os.ReadFile("../../" + file)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, string(data))
		require.NoError(t, err)
	}
	return pool
}
func TestRollback(t *testing.T) {
	pool := database(t)
	ctx := t.Context()
	stop := errors.New("stop")
	err := storage.Within(ctx, pool, func(tx pgx.Tx) error {
		_, err := db.New(tx).Now(ctx)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, "UPDATE menu_items SET stock_quantity=7")
		require.NoError(t, err)
		return stop
	})
	require.ErrorIs(t, err, stop)
	var n int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM menu_items WHERE stock_quantity IS DISTINCT FROM 7").Scan(&n))
	require.Equal(t, 5, n)
	_, err = pool.Exec(ctx, "UPDATE menu_items SET reserved_quantity=99")
	require.Error(t, err)
}
