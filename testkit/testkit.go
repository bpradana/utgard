// Package testkit provides shared adapter conformance assertions.
package testkit

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	hp "github.com/bpradana/utgard"
)

// Check verifies default decoy routes and a caller-provided /real endpoint returning 204.
func Check(t *testing.T, do func(*http.Request) (*http.Response, error)) {
	t.Helper()

	check := func(method, path string, status int) []byte {
		t.Helper()

		r, err := do(httptest.NewRequest(method, path, nil))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = r.Body.Close() }()

		if status == 405 && r.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("wrong Allow: %v", r.Header)
		}

		b, err := io.ReadAll(r.Body)
		if err != nil || r.StatusCode != status {
			t.Fatalf("%s %s: %d %v", method, path, r.StatusCode, err)
		}

		return b
	}

	var rec hp.Record
	if err := json.Unmarshal(check("GET", "/api/admin", 200), &rec); err != nil {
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
