package chi

import (
	"net/http"
	"strings"
	"testing"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
	"github.com/go-chi/chi/v5"
)

func TestAdapter(t *testing.T) {
	e, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	r.Use(New(e))
	r.Get("/real", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	testkit.HTTP(t, r)
}

func TestRegistered(t *testing.T) {
	e, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	Register(r, e)
	r.Get("/real", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	testkit.HTTP(t, r)
}
