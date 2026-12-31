package utgard_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
)

func ExampleNew() {
	e, err := utgard.New(utgard.WithDefaultRoutes(), utgard.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		panic(err)
	}

	w := httptest.NewRecorder()
	e.Middleware(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", "/api/admin", nil))
	fmt.Println(w.Code)
	// Output: 200
}

func TestMiddleware(t *testing.T) {
	e, err := utgard.New(utgard.WithDefaultRoutes(), utgard.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	testkit.HTTP(t, e.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })))
}
