//go:build integration

package integration

import (
	"github.com/Dr0wsyC0der/avito-kitchen/internal/transport"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestCatalog(t *testing.T) {
	mux, err := transport.New(database(t))
	require.NoError(t, err)
	for _, tc := range []struct {
		path string
		code int
		text string
	}{
		{"/api/v1/restaurants?kind=cafe&open=true", 200, "Лист"},
		{"/api/v1/restaurants?limit=101", 400, "INVALID_REQUEST"},
		{"/api/v1/restaurants/10000000-0000-4000-8000-000000000001/menu?limit=1", 200, "Булочка"},
		{"/api/v1/search?q=Чай", 200, "tea"},
		{"/docs", 200, "Scalar"}, {"/openapi.yaml", 200, "3.0.3"},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		require.Equal(t, tc.code, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), tc.text)
	}
}
