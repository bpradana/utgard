# Utgard

**Early-warning deception for Go APIs.** Give automated clients fictional records to explore and see which links they follow. Utgard generates the data locally, without connecting to your application database.

Wrap your Go handler once, after checking that the [reserved routes](docs/production.md) are available. Use a private random secret of at least 32 bytes.

```go
engine, err := utgard.New(utgard.WithSecret(secret), utgard.WithPreset("enterprise"))
if err != nil {
    return err
}
handler := engine.Middleware(app)
```

Use `engine.Investigate(ctx, clientID)` to reconstruct paths, compare time windows and inspect signal evidence. [Configure a verified client identity](docs/production.md#client-identity-and-response-policy) before enabling active responses. The default configuration leaves real routes alone.

[Try the CLI](#try-the-cli) · [Add to a Go service](#add-to-a-go-service) · [Create a scenario](#create-a-scenario) · [Monitor activity](#monitor-activity)

## Explore a fictional organization

```sh
utgard organization --preset enterprise --seed demo --json
utgard audit --all --deep --strict --seed ci
utgard graph --preset commerce
utgard simulate --preset commerce --adaptive --steps 100
```

[Customize an organization](docs/organization.md) to share identities across HR, messaging, projects and other packs. Client summaries connect separate journeys. Adaptive navigation and Redis persistence are opt-in. The CLI prints results to stdout.

## Try the CLI

Use Go 1.25 or later. From a checkout, run `go run ./cmd/utgard --help` or install the CLI with `GOWORK=off go install ./cmd/utgard`. See [CLI troubleshooting](docs/troubleshooting.md#command-not-found) if your shell cannot find the command.

Preview a conversation without starting a server.

```sh
utgard preview --scenario messaging
```

The response includes generated fields and links. Here’s an abbreviated example.

```json
{
  "resource": "conversations",
  "fields": { "status": "open", "visibility": "private" },
  "links": {
    "messages": "/api/v0/resources/...",
    "next": "/api/v0/resources/..."
  }
}
```

To follow a link, start a local server.

```sh
utgard serve --scenario messaging
```

Open [the local demo](http://127.0.0.1:9080/api/admin) in your browser. Click **messages** to read a conversation, or **next** to see another one. Each server starts with a fresh encryption key, so links from `preview` or an earlier run will fail. Stop the server with Ctrl-C.

Explore other built-in scenarios with `utgard list` or follow the [first journey walkthrough](docs/getting-started.md).

## Add to a Go service

The CLI is optional. Embed the library to serve decoys alongside your existing routes. After publication, run this in your application module.

```sh
go get github.com/bpradana/utgard
```

For an unpublished checkout, follow the [local workspace instructions](docs/integration.md#local-development).

This `net/http` example wraps your existing handler and logs interactions with `log/slog`. Pass a dedicated secret generated from at least 32 random bytes.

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

Use the returned handler as your HTTP server’s handler. Check that your application can reserve both paths before enabling it.

| Request in this example | Handler |
|---|---|
| `GET /api/legacy` | Utgard starts a journey |
| `GET /api/v0/resources/…` | Utgard verifies the link and returns the next record or an error |
| `GET /api/admin` | Your application, because `WithRoutes("legacy")` replaces the default entry paths |
| `POST /api/legacy` | Utgard returns 405 with `Allow: GET, HEAD` |

Utgard also handles `HEAD` on its reserved paths. Keep authentication and rate limits on your application routes. See the [runnable Go example](examples/nethttp/main.go) and [framework guide](docs/integration.md) for Fiber v2, Fiber v3, Gin, Echo and Chi. The adapters require Go 1.26 or later.

## Create a scenario

A scenario defines the first resource, its generated fields and the links to other resources. Start in an empty directory and create a logistics scenario.

```sh
utgard init logistics
```

Save the printed template as `logistics.json` and open it. The first resource is `warehouses`. Give each warehouse an operator. Insert this line immediately after the opening brace of `spec.resources.warehouses.fields`, before the existing `id` field.

```text
"operator": { "generator": "faker.company" },
```

Save the file, then validate and preview it from the same directory.

```sh
utgard validate .
utgard preview --dir . --scenario logistics
```

Look for `fields.operator` in the output. Validation reads every supported scenario file in the directory. The preview selects one by name. To use it in your service, add `utgard.WithScenarioFS(os.DirFS("path/to/scenarios"))` and replace the scenario selection with `utgard.WithScenarios("logistics")`.

Run `utgard generators` for available field types. The [scenario workshop](docs/scenarios.md) covers YAML, Faker, relationships and custom Go generators. See the [library scenario](examples/custom/library.yaml) for a complete two-resource example.

See [production controls](docs/production.md#client-identity-and-response-policy) for identity, temporary responses, honeytokens and custom response formats.

## Monitor activity

A discovery request shows that someone found a decoy. A continuation shows that a client followed an encrypted link. Links can be shared, so a journey alone cannot identify a visitor or establish intent.

- [OpenTelemetry, Zap and Zerolog](docs/integrations/README.md) record traces, metrics and structured events.
- [Prometheus](docs/observability.md) tracks requests, rejections and generation latency.
- [Telegram notifications](docs/integrations/README.md#notification-policy) cover deep exploration, sustained traffic, budget exhaustion and engine failures. Use Redis to share cooldowns across replicas.

## Reference

| Task | Guide |
|---|---|
| Explore commands and flags | [CLI reference](docs/cli.md) |
| Understand encrypted links and response formats | [Architecture](docs/architecture.md) |
| Configure editor validation | [Scenario schema](schema/scenario.schema.json) |
| Check route ownership, set budgets and rotate keys | [Production guide](docs/production.md) · [Security](SECURITY.md) |
| Diagnose failures or roll back | [Troubleshooting](docs/troubleshooting.md) |
| Set up mise, run checks or publish modules | [Contributing](CONTRIBUTING.md) |
