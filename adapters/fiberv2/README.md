# Utgard for Fiber v2

Serve decoy routes from a Fiber v2 application. Every other request goes to your own handlers.

## Install

You need Go 1.26 or later. The adapter supports Fiber v2.

```sh
mkdir decoy-demo && cd decoy-demo
go mod init example.com/demo
go get github.com/bpradana/utgard/adapters/fiberv2@v1.0.0-rc.2
```

Keep the version in the command, because Go does not pick a release candidate by itself.

## Example

Save this as `main.go`:

```go
package main

import (
	"context"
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
		Observer: utgard.ObserverFunc(func(_ context.Context, event utgard.Event) {
			if event.Signal != "" {
				log.Printf("%s from %s", event.Signal, event.Client)
			}
		}),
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

Start it, and stop it later with Ctrl+C:

```sh
go mod tidy
UTGARD_SECRET="$(openssl rand -hex 32)" go run .
```

Then send three requests from a second terminal:

```sh
curl -i http://127.0.0.1:8081/health              # 204, your handler
curl -i http://127.0.0.1:8081/api/admin/services  # 401, needs a key from a setting
curl -i http://127.0.0.1:8081/api/admin/settings  # 200, fictional settings
```

The first terminal shows what Utgard noticed:

```text
first_touch from 127.0.0.1
```

To use a fake key and see `decoy_key_used`, follow [the walkthrough](../../docs/getting-started.md#3-play-the-attacker). The paths are the same.

## Good to know

- Call `Use` with the adapter before your sign-in, and after middleware that must see every request, such as access logs. [Middleware order](../../docs/frameworks.md#middleware-order) explains why.
- The adapter copies the method, path and headers of every request, because Fiber reuses their memory. It reads the body only for a trap.
- An ordinary request costs about 0.5 µs extra, and more with each header. [Performance](../../docs/performance.md)
- Behind a proxy, set `Config.Identify`. Without it every visitor has the address of the proxy.

[Utgard](../../README.md) · [MIT license](LICENSE)
