package api

import (
	"strings"
	"testing"
)

// TestSpecCoversRoutes checks that the embedded spec is OpenAPI 3.0.3 and has
// a path entry with every method the services route. Full validation is done
// with a linter (see docs/api/swagger-guide.md); no YAML library is a
// dependency of the module.
func TestSpecCoversRoutes(t *testing.T) {
	spec := strings.ReplaceAll(string(Spec), "\r\n", "\n") // core.autocrlf checkouts
	if !strings.HasPrefix(spec, "openapi: 3.0.3\n") {
		t.Fatal("spec must start with openapi: 3.0.3")
	}
	routes := map[string][]string{
		"/v1/auth/register":  {"post"},
		"/v1/auth/login":     {"post"},
		"/v1/auth/me":        {"get"},
		"/v1/auth/validate":  {"get"},
		"/v1/todos":          {"post", "get"},
		"/v1/todos/{id}":     {"get", "patch", "delete"},
		"/healthz":           {"get"},
		"/readyz":            {"get"},
		"/docs":              {"get"},
		"/docs/openapi.yaml": {"get"},
	}
	for path, methods := range routes {
		i := strings.Index(spec, "\n  "+path+":\n")
		if i < 0 {
			t.Errorf("path %s is missing", path)
			continue
		}
		// The path's block ends at the next top-level path key (two-space indent).
		block := spec[i+1:]
		if j := strings.Index(block[1:], "\n  /"); j >= 0 {
			block = block[:j+1]
		} else if j := strings.Index(block, "\ncomponents:"); j >= 0 {
			block = block[:j]
		}
		for _, m := range methods {
			if !strings.Contains(block, "\n    "+m+":\n") {
				t.Errorf("%s %s is missing", strings.ToUpper(m), path)
			}
		}
	}
}
