package chi_test

import (
	"net/http"
	"testing"

	adapter "github.com/bpradana/utgard/adapters/chi"
	"github.com/bpradana/utgard/internal/adaptertest"
	"github.com/go-chi/chi/v5"
)

func TestAdapter(t *testing.T) {
	t.Parallel()
	adaptertest.Run(t, start)
}

func start(t *testing.T, host *adaptertest.Host) string {
	t.Helper()

	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(adaptertest.HostHeader, "1")
			next.ServeHTTP(w, r)
		})
	})
	router.Use(adapter.New(host.Engine))
	router.Get(adaptertest.RealPath, answer(host, http.StatusOK, "real"))
	router.Get(adaptertest.ChildPath, answer(host, http.StatusOK, "child"))
	router.Get(adaptertest.FailingPath, answer(host, http.StatusTeapot, ""))
	router.Post(adaptertest.RealPath, func(w http.ResponseWriter, r *http.Request) {
		host.Reached()
		adaptertest.Echo(w, r)
	})

	return adaptertest.Serve(t, router)
}

func answer(host *adaptertest.Host, status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		host.Reached()
		w.WriteHeader(status)

		_, _ = w.Write([]byte(body)) //nolint:errcheck // The test notices a short body.
	}
}
