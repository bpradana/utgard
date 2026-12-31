package chi_test

import (
	"net/http"
	"strings"
	"testing"

	subject "github.com/bpradana/utgard/adapters/chi"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
	"github.com/go-chi/chi/v5"
)

func TestAdapter(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	r.Use(subject.New(decoy))
	r.Get("/real", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	testkit.HTTP(t, r)
}

func TestRegistered(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	subject.Register(r, decoy)
	r.Get("/real", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	testkit.HTTP(t, r)
}
