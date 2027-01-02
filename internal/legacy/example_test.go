package utgard_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	utgard "github.com/bpradana/utgard/internal/legacy"
	"github.com/bpradana/utgard/internal/legacy/testkit"
)

func ExampleNew() {
	service, err := utgard.New(utgard.WithDefaultRoutes(), utgard.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		panic(err)
	}

	w := httptest.NewRecorder()
	service.Middleware(http.NotFoundHandler()).ServeHTTP(
		w,
		httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/admin", nil),
	)
	fmt.Println(w.Code)
	// Output: 200
}

func TestMiddleware(t *testing.T) {
	t.Parallel()

	service, err := utgard.New(utgard.WithDefaultRoutes(), utgard.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	testkit.HTTP(
		t,
		service.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})),
	)
}
