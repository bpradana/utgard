# Utgard for Fiber v2

Serve decoy routes from a Fiber v2 application. Every other request goes to your own handlers.

## Install

Use Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/adapters/fiberv2
```

## Example

```go
package main

import (
	"encoding/hex"
	"log"
	"os"

	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/adapters/fiberv2"
	"github.com/gofiber/fiber/v2"
)

func main() {
	secret, err := hex.DecodeString(os.Getenv("UTGARD_SECRET"))
	if err != nil {
		log.Fatal(err)
	}

	engine, err := utgard.New(utgard.Config{
		Secret: secret,
		Decoys: []utgard.Decoy{
			{Path: "/api/admin/settings", Kind: "settings", ID: 1, Issues: true},
			{Path: "/api/admin/services", Kind: "services", ID: 2, Requires: 1},
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	app := fiber.New()
	app.Use(adapter.New(engine))
	app.Get("/health", func(c *fiber.Ctx) error { return c.SendStatus(204) })

	log.Fatal(app.Listen("127.0.0.1:8081"))
}
```

Run it with `UTGARD_SECRET="$(openssl rand -hex 32)" go run .` and try these requests:

```sh
curl -i http://127.0.0.1:8081/api/admin/settings  # 200, fictional settings
curl -i http://127.0.0.1:8081/api/admin/services  # 401, needs a key from a setting
curl -i http://127.0.0.1:8081/health              # 204, your handler
```

## Good to know

- Call `Use` with the adapter before your sign-in and logging middleware. Otherwise your sign-in answers first, and decoy keys on real routes stay unnoticed.
- The adapter copies the method, path and headers of every request, because Fiber reuses their memory. It reads the body only for a trap.
- Behind a proxy, set `Config.Identify`. Without it every visitor has the address of the proxy.

[Utgard](../../README.md) · [MIT license](LICENSE)
