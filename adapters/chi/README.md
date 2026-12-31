# Utgard for Chi v5

Use Chi v5 middleware to serve fictional records on selected paths. In this example, Utgard handles `/api/legacy` and the continuation prefix `/api/v0/resources/`. Your application handles `/health` and other routes.

## Install

Use Go 1.26 or later. Run this in your application's module.

```sh
go get github.com/bpradana/utgard/adapters/chi@v0.2.0
```

## Example

Save this as `main.go`.

```go
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/adapters/chi"
	"github.com/go-chi/chi/v5"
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
	app := chi.NewRouter()
	app.Use(adapter.New(engine))
	app.Get("/health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	srv := http.Server{Addr: "127.0.0.1:8081", Handler: app, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
```

Register middleware before defining routes. Chi also accepts the standard engine.Middleware directly.

Run `UTGARD_SECRET="$(openssl rand -hex 32)" go run .`. From another terminal check the following, then stop with Ctrl-C.

```sh
base=http://127.0.0.1:8081
curl -i "$base/api/legacy"            # 200 with a conversation
curl -i "$base/health"                # 204 from Chi v5
curl -i -X POST "$base/api/legacy"    # 405
curl -i "$base/api/v0/resources/bad"  # 404
```

## Mounting in an existing service

Reserve unused paths and supply a dedicated secret generated from at least 32 random bytes. Add `utgard.WithObserver(utgard.Slog(slog.Default()))` to the engine options to log visits with `log/slog`. Keep continuation URLs out of access logs.

Use middleware for application-wide honeytoken checks and temporary responses. For route-only handling, replace the `Use` call with `adapter.Register(app, engine)`. Only requests reaching registered routes will be checked. Review [middleware order](../../docs/adapters/README.md).

[Utgard](../../README.md) · [Documentation](../../docs/README.md) · [MIT license](LICENSE)
