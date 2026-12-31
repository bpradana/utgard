# Add Utgard to Echo v5

Use Go 1.26 or later. Follow [workspace setup](../installation.md) including the version replacement, then run `go work use ../utgard/adapters/echo` in the sample app. Save this as `main.go`.

```go
package main

import (
	"log"
	"os"

	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/adapters/echo"
	"github.com/labstack/echo/v5"
)

func main() {
	engine, err := utgard.New(
		utgard.WithSecret(os.Getenv("UTGARD_SECRET")),
		utgard.WithRoutes("legacy"),
		utgard.WithScenarios("messaging"),
	)
	if err != nil {
		log.Fatal(err)
	}
	app := echo.New()
	app.Use(adapter.New(engine))
	app.GET("/health", func(c *echo.Context) error { return c.NoContent(204) })
	log.Fatal(app.Start("127.0.0.1:8081"))
}
```

Echo v5 passes a pointer to echo.Context. Check any earlier middleware that redirects unknown paths.

Run `UTGARD_SECRET="$(openssl rand -hex 32)" go run .`. From another terminal check the following, then stop with Ctrl-C.

```sh
base=http://127.0.0.1:8081
curl -i "$base/api/legacy"            # 200 with a conversation
curl -i "$base/health"                # 204 from Echo v5
curl -i -X POST "$base/api/legacy"    # 405
curl -i "$base/api/v0/resources/bad"  # 404
```

If authentication intercepts the first request, check [mounting order](README.md). For individual routes, replace the Use call with `adapter.Register(app, engine)`.
