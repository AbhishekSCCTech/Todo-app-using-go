package todo

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AbhishekSCCTech/Todo-app-using-go/docs/api"
)

func TestMountDocs(t *testing.T) {
	mux := http.NewServeMux()
	MountDocs(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	get := func(path string) (*http.Response, []byte) {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, body
	}

	resp, body := get("/docs")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/docs status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("/docs content-type = %q, want text/html", ct)
	}
	for _, want := range []string{"swagger-ui-dist@5", "SwaggerUIBundle", `url: "/docs/openapi.yaml"`} {
		if !bytes.Contains(body, []byte(want)) {
			t.Errorf("/docs page does not contain %q", want)
		}
	}

	resp, body = get("/docs/openapi.yaml")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/docs/openapi.yaml status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/yaml" {
		t.Errorf("/docs/openapi.yaml content-type = %q, want application/yaml", ct)
	}
	if !bytes.Equal(body, api.Spec) {
		t.Error("/docs/openapi.yaml does not return the embedded spec")
	}
}
