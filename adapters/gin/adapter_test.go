package gin_test

import (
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

	r := gin.New()
	r.Use(subject.New(decoy))
	r.GET("/real", func(c *gin.Context) { c.Status(204) })
	testkit.HTTP(t, r)
}

func TestRegistered(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	subject.Register(r, decoy)
	r.GET("/real", func(c *gin.Context) { c.Status(204) })
	testkit.HTTP(t, r)
}
