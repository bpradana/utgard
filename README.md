# Utgard

**Early-warning deception for Go APIs.**

Imagine your app has no admin API. Someone requests `/api/admin` anyway. Utgard can answer with a fictional conversation, complete with links to messages and attachments. If the visitor follows a link, you can see which record caught their attention.

Utgard runs inside your Go service and generates records without querying your database. You choose which paths it owns. Your application keeps its usual authentication and authorization checks.

## Install

In your application module, run `go get github.com/bpradana/utgard@v0.2.0`. To install the optional CLI, run `go install github.com/bpradana/utgard/cmd/utgard@v0.2.0`.

## Try it locally

From the root of an Utgard checkout, with Go 1.25 or later, run this in a POSIX shell.

```sh
GOWORK=off go run ./cmd/utgard serve --scenario messaging --observe
```

Open [the conversation](http://127.0.0.1:9080/api/admin) in a browser. Select **messages**, then **parent**. Check the conversation ID. You're back at the same conversation.

Prefer JSON? In another terminal, run `curl -s http://127.0.0.1:9080/api/admin`. Here's an abbreviated response. The values will vary.

```json
{
  "resource": "conversations",
  "fields": {"status": "open", "visibility": "channel"},
  "links": {
    "messages": "/api/v0/resources/…",
    "next": "/api/v0/resources/…"
  }
}
```

Use links from your own response.

## See what the visitor did

With `--observe`, watch the server terminal for JSON events and local alerts. Expect `first_touch` when you open the conversation and `first_exploration` when you follow **messages**. [Try two clients](docs/getting-started.md#observe-two-clients) on the same journey. When you finish, stop the server with Ctrl-C. Restarting it gives the demo a new encryption key.

In your own service, attach an **observer** to see events. Opening the conversation produces a `discovery` event at depth 0. Following **messages** produces an `exploration` event at depth 1. Both share a journey ID.

Here's a complete wrapper for a Go HTTP handler. [Install the module](docs/installation.md) first. Reserve `/api/legacy` and everything under `/api/v0/resources/` for this example.

```go
package server

import (
	"log/slog"
	"net/http"

	"github.com/bpradana/utgard"
)

func WithDecoys(app http.Handler, secret string) (http.Handler, error) {
	engine, err := utgard.New(
		utgard.WithSecret(secret),
		utgard.WithRoutes("legacy"),
		utgard.WithScenarios("messaging"),
		utgard.WithObserver(utgard.Slog(slog.Default())),
	)
	if err != nil {
		return nil, err
	}
	return engine.Middleware(app), nil
}
```

Call this once at startup with a dedicated secret generated from at least 32 random bytes. Serve the returned handler. Now `GET /api/legacy` produces a log entry, and `/api/admin` goes to your app because you only reserved `legacy`. Choose entry paths explicitly. Use `WithDefaultRoutes()` only if you can reserve [every demo path](docs/reference/defaults.md).

A visit is a reason to investigate. Scanners and coworkers can find these paths too. Blocking and other responses require an explicit decision from your application.

## Optional modules

Each module has its own install command and example.

- **Frameworks** · [Chi](adapters/chi/README.md) · [Echo](adapters/echo/README.md) · [Fiber v2](adapters/fiberv2/README.md) · [Fiber v3](adapters/fiberv3/README.md) · [Gin](adapters/gin/README.md)
- **Monitoring** · [OpenTelemetry](integrations/otel/README.md) · [Prometheus](integrations/prometheus/README.md) · [Zap](integrations/zap/README.md) · [Zerolog](integrations/zerolog/README.md)
- **Alerts and shared state** · [Telegram](integrations/telegram/README.md) · [Redis](integrations/redis/README.md)

## Where to go next

- [Walk through your first requests](docs/getting-started.md) and see what changes when you refresh.
- [Add Utgard to a service](docs/integration.md) with net/http, Chi, Echo, Gin, or Fiber.
- [Build a scenario](docs/scenarios.md) or [customize the fictional company](docs/organization.md).
- [Investigate a visit](docs/investigations.md) and [set up notifications](docs/operations/alerting.md).
- [Review deployment safety](docs/production.md) before using real traffic.

[MIT license](LICENSE) · [Documentation](docs/README.md) · [CLI](docs/cli.md) · [Security](SECURITY.md) · [Changes](CHANGELOG.md) · [Contributing](https://github.com/bpradana/utgard/blob/main/CONTRIBUTING.md)
