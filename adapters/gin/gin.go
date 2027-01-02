// Package gin connects Utgard to Gin.
package gin

import (
	"net/http"

	"github.com/bpradana/utgard"
	"github.com/gin-gonic/gin"
)

// New returns middleware for gin.Engine.Use. Put it before middleware that writes responses or checks credentials.
func New(engine *utgard.Engine) gin.HandlerFunc {
	return func(c *gin.Context) {
		passed := false
		next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			passed = true

			c.Next()
		})

		engine.Middleware(next).ServeHTTP(c.Writer, c.Request)

		if !passed {
			// Without this, Gin writes its own 404 page when a decoy answers 404 without a body.
			c.Writer.WriteHeaderNow()
			c.Abort()
		}
	}
}
