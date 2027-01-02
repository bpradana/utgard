package gin_test

import (
	"net/http"
	"testing"

	adapter "github.com/bpradana/utgard/adapters/gin"
	"github.com/bpradana/utgard/internal/adaptertest"
	"github.com/gin-gonic/gin"
)

func TestAdapter(t *testing.T) {
	t.Parallel()
	adaptertest.Run(t, start)
}

func start(t *testing.T, host *adaptertest.Host) string {
	t.Helper()

	router := gin.New()
	router.Use(func(c *gin.Context) { c.Header(adaptertest.HostHeader, "1") }, adapter.New(host.Engine))
	// This handler must not run after the adapter answered.
	router.Use(func(c *gin.Context) {
		if c.Writer.Written() {
			t.Error("the chain continued after a decoy")
		}
	})

	reached := func(handler gin.HandlerFunc) gin.HandlerFunc {
		return func(c *gin.Context) {
			host.Reached()
			handler(c)
		}
	}

	router.GET(adaptertest.RealPath, reached(func(c *gin.Context) { c.String(http.StatusOK, "real") }))
	router.GET(adaptertest.ChildPath, reached(func(c *gin.Context) { c.String(http.StatusOK, "child") }))
	router.GET(adaptertest.FailingPath, reached(func(c *gin.Context) { c.AbortWithStatus(http.StatusTeapot) }))
	router.POST(adaptertest.RealPath, reached(func(c *gin.Context) { adaptertest.Echo(c.Writer, c.Request) }))

	return adaptertest.Serve(t, router)
}
