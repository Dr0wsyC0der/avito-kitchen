package app

import (
	"context"
	"github.com/getkin/kin-openapi/openapi3"
	validation "github.com/oapi-codegen/nethttp-middleware"
	"io"
	"net/http"
)

func Routes(spec *openapi3.T, raw []byte, api http.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html lang="ru"><meta charset="utf-8"><title>Avito Kitchen API</title><div id="app"></div><script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.89.0"></script><script>Scalar.createApiReference('#app',{url:'/openapi.yaml'})</script></html>`)
	})
	validate := validation.OapiRequestValidatorWithOptions(spec, &validation.Options{ErrorHandlerWithOpts: func(_ context.Context, _ error, w http.ResponseWriter, _ *http.Request, opts validation.ErrorHandlerOpts) {
		Error(w, opts.StatusCode, "INVALID_REQUEST", "Check path, headers and request fields")
	}})
	mux.Handle("/", validate(api))
	return mux
}
