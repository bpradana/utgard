// Package testkit provides shared adapter conformance assertions.
package testkit

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	hp "github.com/bpradana/utgard/internal/legacy"
)

// Check verifies default decoy routes and a caller-provided /real endpoint returning 204.
func Check(t *testing.T, do func(*http.Request) (*http.Response, error)) {
	t.Helper()

	check := func(method, path string, status int) []byte {
		t.Helper()

		return checkRequest(t, do, method, path, status)
	}

	var rec hp.Record

	err := json.Unmarshal(check("GET", "/api/admin", 200), &rec)
	if err != nil {
		t.Fatal(err)
	}

	check("GET", rec.Links["next"], 200)
	check("GET", "/api/v0/resources/bad", 404)
	check("GET", "/real", 204)

	for _, method := range []string{"POST", "PUT", "OPTIONS"} {
		check(method, "/api/admin", 405)
		check(method, rec.Links["next"], 405)
	}

	if len(check("HEAD", "/api/admin", 200)) != 0 {
		t.Fatal("HEAD returned body")
	}
}

// HTTP runs Check against an in-memory HTTP handler.
func HTTP(t *testing.T, h http.Handler) {
	t.Helper()
	Check(t, func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w.Result(), nil
	})
}

func checkRequest(t *testing.T, do func(*http.Request) (*http.Response, error),
	method, path string, status int,
) []byte {
	t.Helper()

	response, err := do(httptest.NewRequestWithContext(t.Context(), method, path, nil))
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		closeErr := response.Body.Close()
		if closeErr != nil {
			t.Error(closeErr)
		}
	}()

	if status == 405 && response.Header.Get("Allow") != "GET, HEAD" {
		t.Fatalf("wrong Allow: %v", response.Header)
	}

	b, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != status {
		t.Fatalf("%s %s: %d %v", method, path, response.StatusCode, err)
	}

	return b
}
