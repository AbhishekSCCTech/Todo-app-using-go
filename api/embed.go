// Package api embeds the OpenAPI contracts so each service can serve its own spec.
package api

import _ "embed"

//go:embed auth.openapi.yaml
var AuthSpec []byte

//go:embed todo.openapi.yaml
var TodoSpec []byte
