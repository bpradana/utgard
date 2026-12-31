# Utgard

A Go HTTP honeypot that serves fictional, linked API records. Discoveries start independent journeys. Each signed link carries enough state for another replica to continue the journey. No visitor database or remote generation service is needed.

## Try it locally

```sh
go run ./cmd/utgard list
go run ./cmd/utgard preview --scenario messaging
go run ./cmd/utgard simulate --scenario documents --steps 1000
go run ./cmd/utgard serve
# In another shell
curl http://127.0.0.1:9080/api/admin
```

The preview server binds to loopback and uses an ephemeral signing key. Follow any returned link on the same origin. The browser can request text/html. JSON is the default.

## Embed

The core requires Go 1.25+. After publication install with `go get github.com/bpradana/utgard`. See [local workspace setup](CONTRIBUTING.md) for development.

```go
engine, err := utgard.New(
    utgard.WithSecret(os.Getenv("UTGARD_SECRET")),
    utgard.WithPreset("enterprise"),
)
if err != nil {
    return err
}
handler := engine.Middleware(mux)
```

See the [runnable example](examples/nethttp/main.go). Install a single adapter under `github.com/bpradana/utgard/adapters/` and register before authentication, logging, and body capture. Each adapter directory contains an executable integration test.

| Framework | Import suffix | Middleware |
|---|---|---|
| Fiber v3 | fiberv3 | app.Use(fiberv3.New(engine)) |
| Fiber v2 (legacy) | fiberv2 | app.Use(fiberv2.New(engine)) |
| Gin | gin | router.Use(ginadapter.New(engine)) |
| Echo v5 | echo | server.Use(echoadapter.New(engine)) |
| Chi v5 | chi | router.Use(chiadapter.New(engine)) |

Use an import alias for packages sharing your router's name. Each adapter also provides Register(router, engine) for direct routing. Choose one registration style. Check engine.Routes() for collisions with your application's static and parameterized paths.

## Author a scenario

```sh
mkdir -p custom
go build -o ./bin/utgard ./cmd/utgard
(cd custom && ../bin/utgard init logistics)
./bin/utgard validate custom
./bin/utgard preview --dir custom --scenario logistics
./bin/utgard graph --dir custom --scenario logistics
```

Use [the editor schema](schema/scenario.schema.json) for JSON and YAML, then load the directory with `utgard.WithScenarioFS(os.DirFS("custom"))` and `utgard.WithScenarios("logistics")`. Only supply trusted directories. Files are compiled at startup. See [configuration and operation](docs/production.md) and [security](SECURITY.md).
