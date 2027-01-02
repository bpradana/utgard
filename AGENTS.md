# AGENTS.md

Utgard is a Go library that serves decoy API routes and reports who touches them. It runs inside other people's services, in front of real traffic.

When goals conflict, this is the order: **safety of the host application, reliable detection, realism, features.**

## Rules that are never worth breaking

- **The host comes first.** A request for a path that Utgard does not own reaches the host exactly once and unchanged, unless a `Decide` function refuses the client. A failure inside Utgard never becomes a failure of the host.
- **Nothing slow in a request.** Observers, stores and alerts run outside it. Never sleep or hold a connection open.
- **A decoy key never opens a real route.**
- **No secrets in events, logs, metrics or errors.** That includes keys, bodies and query strings.
- **Only fictional data.** No real company names, vendor key prefixes or game names.
- **No text that two deployments share.** Anything a visitor can see comes from the secret or the host profile. `TestDeploymentsShareNoText` checks this.
- **Nothing that attacks back.** No code that runs on a visitor's machine, and no prompt injection in responses.
- **No claims about defeating a particular tool,** in code or docs.
- Send test traffic only to servers that you start on `127.0.0.1`. Never download or run attack frameworks.

## Layout

| Path | What it is |
|---|---|
| `/` | The core. Start with `config.go` and `engine.go`. |
| `builtin/` | Default fictional records |
| `alerts/` | Severity, cooldown, rate limit and delivery |
| `internal/` | IDs, keys, routes, queues, tracking, `learn`, and the test suite shared by the adapters |
| `adapters/*`, `integrations/*`, `cmd/utgard` | Separate modules |
| `experimental/*` | Separate modules that stay at v0 |

Every directory in the last two rows has its own `go.mod`, with a `replace` line that points to the core in this checkout. Keep that line; `mise run pin` removes it for releases.

The core imports only the standard library and `golang.org/x/time`, and never another module of this repository. The linter enforces this. The core supports Go 1.25, and the other modules Go 1.26.

## Commands

Run Go commands with `GOWORK=off`, in the directory of the module you changed. Running `go test ./...` at the root does **not** test the other modules.

```sh
GOWORK=off go test -race ./...   # one module
mise run fmt                     # format everything
mise run lint                    # strict lint in every module
mise run check --quality         # everything CI runs first; takes some minutes
```

After a change to the core, test the other modules as well. `mise run test` does it.

## Code

- At most complexity 8, 60 lines and 40 statements in a function, and 120 columns. This includes tests. Split a function instead of adding a `nolint`.
- Write the failing test first. Never delete or weaken a test to get a pass.
- Prefer concrete types and direct code. Add an interface or an option only when something needs it today.
- Comments explain why, not what.
- Use `testing/synctest` for anything that depends on time. Where real time is unavoidable, CI machines can be ten times slower than yours: poll for a condition, and do not rely on fixed delays.
- Redis tests use `miniredis`, not a real server.
- Record IDs, decoy keys and `Decoy.ID` values are a stored format. Changing how they are made breaks every deployment.

## Docs

- Readers are people, often busy or worried. Lead with what they want to do, in short sentences, with real output.
- CI compiles each Go example that starts with `package`.
- Record design choices in `docs/decisions.md`. Update `docs/api-v1.md` when the public API changes, and ask the owner first.

## Git

- Small commits that each build and pass.
- Do not push, tag or release unless the owner asks. A published Go version can never be replaced. [CONTRIBUTING.md](CONTRIBUTING.md) has the release order.
