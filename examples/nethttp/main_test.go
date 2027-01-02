package main

import (
	"strings"
	"testing"
)

func TestRunShowsTheFullChain(t *testing.T) {
	t.Parallel()

	var output strings.Builder

	err := run(t.Context(), &output)
	if err != nil {
		t.Fatal(err)
	}

	want := `1. GET /api/admin/services without a key: 401
2. GET /api/admin/settings: 200, a setting shows an api_key
3. GET /api/admin/services with that key: 200
   CRITICAL decoy_key_used: key from decoy 1 used on decoy 2 by 127.0.0.1, status 200
4. GET /orders with that key: 401 from the real application
   CRITICAL decoy_key_used: key from decoy 1 used on a real route by 127.0.0.1
5. GET /orders with a real token: 200 from the real application
`
	if output.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", &output, want)
	}
}
