// Package gin connects Utgard to gin.
package gin

import (
	"strings"

	hp "github.com/bpradana/utgard"
	"github.com/gin-gonic/gin"
)

// New returns middleware that forwards unrelated requests.
func New(e *hp.Engine) gin.HandlerFunc {
	return func(client *gin.Context) {
		if e.Serve(client.Writer, client.Request) {
			client.Abort()

			return
		}

		client.Next()
	}
}

// Register mounts individual routes as an alternative to middleware.
func Register(r gin.IRoutes, e *hp.Engine) {
	for _, p := range e.Routes() {
		p = strings.ReplaceAll(p, "{ref}", ":ref")
		r.Any(p, func(client *gin.Context) {
			e.ServeHTTP(client.Writer, client.Request)
		})
	}
}
