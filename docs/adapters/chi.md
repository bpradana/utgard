# Add Utgard to Chi v5

Use Go 1.26 or later. Follow [workspace setup](../installation.md) including the version replacement, then run `go work use ../utgard/adapters/chi` in the sample app. Save this as `main.go`.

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

If authentication intercepts the first request, check [mounting order](README.md). For individual routes, replace the Use call with `adapter.Register(app, engine)`.
