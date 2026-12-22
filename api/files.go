package api

import _ "embed"

//go:embed openapi.yaml
var Kitchen []byte

//go:embed restaurant.yaml
var Restaurant []byte
