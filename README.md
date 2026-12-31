# Utgard

Utgard is a Go HTTP honeypot. It serves fictional records on routes you reserve and passes unrelated requests to your application. Following a signed link opens another record in the same journey, even on another replica. The engine needs no visitor database or remote data service.

A journey is a chain of requests, not a verified identity. Keep your existing authentication, rate limits and gateway protections.

## Install the CLI

With Go 1.25 or later, install the command from GitHub once the module is published. Pin a published tag in place of `@latest` for reproducible builds.

```sh
go install github.com/bpradana/utgard/cmd/utgard@latest
bindir=$(go env GOBIN)
export PATH="${bindir:-$(go env GOPATH)/bin}:$PATH"
utgard version
utgard preview --scenario messaging --seed demo
```

Before publication, run `GOWORK=off go install ./cmd/utgard` from the checkout or use `mise run install-cli`. Go places the binary in GOBIN or, by default, GOPATH/bin. The repository root provides the library. Installing the command does not configure a server.

## Try it in one minute

Start in the Utgard checkout with Go 1.25 or later. These commands run the core without a multi-module workspace. You do not need a Git hook, signing key or running application. If your Go command is a mise shim, review .mise.toml and run `mise trust` first.

```sh
GOWORK=off go run ./cmd/utgard preview --scenario messaging --seed demo
GOWORK=off go run ./cmd/utgard serve --scenario messaging
```

Leave the server running. In another terminal, request a local record.

```sh
curl -fsS http://127.0.0.1:9080/api/admin
```

Expect a JSON object with scenario `messaging`, resource `conversations`, page `0` and a `links.next` path. Use paths from this server, since the preview command uses a different key. Stop the server with Ctrl-C before starting a new preview. The [first journey guide](docs/getting-started.md) shows how to follow a link and check the boundary.

## Choose your next step

- **Monitor and alert.** [Connect logs, traces, metrics and Telegram](docs/integrations/README.md).

- **Add Utgard to a service.** Start with the [application integration guide](docs/integration.md). It covers local workspaces, versioned modules and a complete Fiber v3 example. Standard Go HTTP is built in. Fiber v2 and v3, Gin, Echo and Chi have separate adapters.
- **Create your own data.** Start with the [museum workshop](docs/scenarios.md). You can work entirely in YAML or JSON.
- **Develop Utgard itself.** Follow [Contributing](CONTRIBUTING.md) for mise, the multi-module workspace, optional Git hooks and CI checks. The workspace uses Go 1.26.10.

## Generate sample fields

Use [24 Faker generators](docs/scenarios.md#add-realistic-sample-data-with-faker) in YAML or JSON. Run `go run ./cmd/utgard generators --json` to list every available generator.

```yaml
fields:
  display_name: {generator: faker.name}
  contact: {generator: faker.email}
  organization: {generator: faker.company}
```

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

## Documentation

| Goal | Guide |
|---|---|
| Run a local journey and follow a link | [Getting started](docs/getting-started.md) |
| Mount one of six HTTP integrations | [Integration guide](docs/integration.md) |
| Understand signed state and response formats | [Architecture](docs/architecture.md) |
| Design and validate a custom domain | [Scenario authoring](docs/scenarios.md) and [library example](examples/custom/library.yaml) |
| Explore commands, flags and reproducible output | [CLI reference](docs/cli.md) |
| Configure keys, budgets and deployments | [Production guide](docs/production.md) |
| Interpret metrics and alerts | [Observability](docs/observability.md) |
| Diagnose an issue or roll back | [Troubleshooting](docs/troubleshooting.md) |
| Run checks or release a module | [Contributing](CONTRIBUTING.md) |
