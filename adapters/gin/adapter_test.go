package gin_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	subject "github.com/bpradana/utgard/adapters/gin"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
	"github.com/gin-gonic/gin"
)

func TestAdapter(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.Use(subject.New(decoy))
	router.GET("/real", func(c *gin.Context) { c.Status(204) })
	testkit.HTTP(t, router)
}

func TestRegistered(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	subject.Register(router, decoy)
	router.GET("/real", func(c *gin.Context) { c.Status(204) })
	testkit.HTTP(t, router)

	for _, path := range []string{"/api/%61dmin", "/api/v0%2Fresources/bad"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

		if response.Code != http.StatusNotFound {
			t.Errorf("%s returned %d", path, response.Code)
		}
	}
}
