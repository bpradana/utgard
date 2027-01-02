package orgsim_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/experimental/orgsim"
)

func Example() {
	secret := bytes.Repeat([]byte("s"), 32) // Use 32 random bytes that are the same on every replica.

	company, err := orgsim.New(orgsim.Config{
		Secret:       secret,
		Organization: orgsim.Organization{Profile: "commerce", Employees: 90},
	})
	if err != nil {
		panic(err)
	}

	engine, err := utgard.New(utgard.Config{
		Secret: secret,
		Source: company,
		Decoys: []utgard.Decoy{
			{Path: "/api/internal/employees", Kind: "employee", ID: 1},
			{Path: "/api/internal/invoices", Kind: "invoice", ID: 2},
		},
	})
	if err != nil {
		panic(err)
	}

	handler := engine.Middleware(http.NotFoundHandler()) // Your application.

	for _, path := range []string{"/api/internal/employees", "/health"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil)) //nolint:noctx // An example.
		fmt.Println(path, recorder.Code)
	}

	// Output:
	// /api/internal/employees 200
	// /health 404
}
