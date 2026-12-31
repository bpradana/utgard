# Add Utgard to a Go service

## Try the bundled server

From the Utgard repository root, run the [net/http example](../examples/nethttp/main.go). OpenSSL generates a temporary secret for this process.

```sh
UTGARD_SECRET="$(openssl rand -hex 32)" GOWORK=off go run ./examples/nethttp
```

In a second terminal, try `curl -i http://127.0.0.1:8080/health` and `curl -i http://127.0.0.1:8080/api/admin`. The application returns 204 for health. Utgard returns a fictional company for admin. This example explicitly reserves the demo routes and has no event logger. Stop it with Ctrl-C.

## Add logging and choose a single entry

Follow the [installation guide](installation.md) in an empty app. Save this as `main.go` there.

```go
package main

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/bpradana/utgard"
)

func main() {
	engine, err := utgard.New(
		utgard.WithSecret(os.Getenv("UTGARD_SECRET")),
		utgard.WithRoutes("legacy"),
		utgard.WithScenarios("messaging"),
		utgard.WithObserver(utgard.Slog(slog.Default())),
	)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           engine.Middleware(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}
```

Run `UTGARD_SECRET="$(openssl rand -hex 32)" go run .`. Visit [the legacy endpoint](http://127.0.0.1:8080/api/legacy) and follow **messages**. Look for `discovery` and `exploration` in the terminal. Compare the journey IDs. Now try `/health`. The mux returns 204 without a decoy event.

## Apply this to an existing application

Create one engine at startup. Your code supplies the secret. Wrap the handler that already protects your real routes. Check [route ownership](guides/choosing-routes.md) before choosing where to put authentication and access logs.

- `Middleware(next)` passes unrelated requests to the application by default.
- `Serve(w, r)` returns false without writing on a miss. Use it for custom dispatch.
- `ServeHTTP` ends unmatched requests with 404. The standalone preview uses this form.
- For another transport, pass a query-free path, method and Accept to `HandleWithMetadata`. Supply identity and header access for tracking and token checks. Write the returned status, headers, content type and body only when handled.

Use `testkit.HTTP(t, handler)` with default decoy paths and a real `/real` endpoint returning 204. It checks methods, a valid link, an invalid link and pass-through. For custom paths, adapt those checks to your routes.

[Choose a framework](adapters/README.md) · [Understand the logs](observability.md)
