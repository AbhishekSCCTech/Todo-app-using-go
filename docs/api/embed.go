// Package api embeds the OpenAPI document of the platform, served by the
// todo service at /docs/openapi.yaml.
package api

import _ "embed"

// Spec is the OpenAPI 3 document (openapi.yaml).
//
//go:embed openapi.yaml
var Spec []byte
