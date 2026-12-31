# Add Utgard to Fiber v2

Use Go 1.26 or later. Follow [workspace setup](../installation.md) including the version replacement, then run `go work use ../utgard/adapters/fiberv2` in the sample app. Save this as `main.go`.

```go
package main

import (
	"log"
	"os"

	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/adapters/fiberv2"
	"github.com/gofiber/fiber/v2"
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
	app := fiber.New()
	app.Use(adapter.New(engine))
	app.Get("/health", func(c *fiber.Ctx) error { return c.SendStatus(204) })
	log.Fatal(app.Listen("127.0.0.1:8081"))
}
```

This adapter passes c.UserContext() to the engine. Copy any borrowed header values before retaining them in host callbacks.

Run `UTGARD_SECRET="$(openssl rand -hex 32)" go run .`. From another terminal check the following, then stop with Ctrl-C.

```sh
base=http://127.0.0.1:8081
curl -i "$base/api/legacy"            # 200 with a conversation
curl -i "$base/health"                # 204 from Fiber v2
curl -i -X POST "$base/api/legacy"    # 405
curl -i "$base/api/v0/resources/bad"  # 404
```

If authentication intercepts the first request, check [mounting order](README.md). For individual routes, replace the Use call with `adapter.Register(app, engine)`.
