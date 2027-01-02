# Utgard for Gin

Serve decoy routes from a Gin application. Every other request goes to your own handlers.

## Install

Use Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/adapters/gin
```

## Example

```go
package main

import (
	"encoding/hex"
	"log"
	"os"

	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/adapters/gin"
	"github.com/gin-gonic/gin"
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

	router := gin.New()
	router.Use(adapter.New(engine))
	router.GET("/health", func(c *gin.Context) { c.Status(204) })

	log.Fatal(router.Run("127.0.0.1:8081"))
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
- After a decoy answers, the adapter aborts the Gin chain. Later middleware does not run.
- Behind a proxy, set `Config.Identify`. Without it every visitor has the address of the proxy.

[Utgard](../../README.md) · [MIT license](LICENSE)
