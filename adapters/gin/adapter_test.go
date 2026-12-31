package gin

import (
	"strings"
	"testing"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
	"github.com/gin-gonic/gin"
)

func TestAdapter(t *testing.T) {
	e, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.Use(New(e))
	r.GET("/real", func(c *gin.Context) { c.Status(204) })
	testkit.HTTP(t, r)
}

func TestRegistered(t *testing.T) {
	e, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	Register(r, e)
	r.GET("/real", func(c *gin.Context) { c.Status(204) })
	testkit.HTTP(t, r)
}
