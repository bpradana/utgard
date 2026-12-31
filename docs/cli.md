# Utgard CLI

[Install the command](installation.md) or use `GOWORK=off go run ./cmd/utgard` from a checkout. Run `utgard help` for a command list and `utgard help simulate` for one command's flags.

## Explore locally

| Try | Result |
|---|---|
| `utgard version` | Build version. Also available through `--version`. |
| `utgard list --preset commerce` | Selected scenario names |
| `utgard routes --continuation records --json` | Reserved paths including `/api/records/{ref}` |
| `utgard organization --profile logistics --seed demo --json` | Resolved company settings |
| `utgard preview --scenario messaging --seed demo` | One JSON record per selected scenario |
| `utgard serve --scenario messaging` | Local preview on [127.0.0.1:9080](http://127.0.0.1:9080/api/admin). Stop with Ctrl-C. |
| `utgard completion zsh` | Completion script on stdout. Also supports bash (default), fish and powershell. |

Add `--observe` to `serve` for JSON events, local alerts and delivery diagnostics on stdout. Startup warnings go to stderr. [Try two clients](getting-started.md#observe-two-clients) without external credentials. Ctrl-C shuts down the server and drains queued alerts with a deadline.

Serve always uses fresh random keys and rejects a seed. Preview links belong to a separate in-memory store. Use the running server's own links.

## Build and check scenarios

Run file examples from the checkout root.

| Try | Result |
|---|---|
| `utgard init lending` | Print a JSON starter. Redirect stdout to save it. |
| `utgard schema` | Print the editor schema |
| `utgard generators --json` | List available generator names |
| `utgard validate examples/custom --scenario library` | Load and validate files, then print the selection |
| `utgard graph --preset enterprise` | Mermaid source for declared relationships |
| `utgard audit --preset all --deep --strict --seed ci` | Check reachability and sample business rules. Fail even on warnings. |
| `utgard simulate --preset enterprise --adaptive --steps 100` | Walk deployment entries in memory using one client for feedback |
| `utgard simulate --catalog --scenario messaging --steps 100` | Start at a temporary route per selected scenario |
| `utgard benchmark --scenario messaging --steps 100` | Report bytes and elapsed time for in-memory generation per scenario |

The walker varies link choices and restarts at the entry when a finite collection runs out of links. Adaptive simulation also restarts every 20 steps. It does not exercise HTTP transport. `--steps` accepts 1 through 1,000,000, default 100 per entry. Preview always stops after one record per scenario. A fixed seed reuses a journey ID, so seeded simulations cannot measure distinct visitors.

## Choose inputs

- `--preset` defaults to `all`. Use `--preset minimal` to mirror the Go default. `--all` is redundant. `--scenario` overrides the selection. See [catalog](scenarios/built-in-scenarios.md).
- `--dir` adds trusted scenario files recursively. The positional directory on `validate` takes precedence. Keep unrelated YAML and JSON elsewhere.
- `--profile` chooses business defaults. `--organization` loads a separate company file. `--at YYYY-MM-DD` fixes the observation date at midnight UTC.
- `--continuation` takes a relative path such as `records`. The CLI base is `/api`.
- `--seed` works with preview, organization, audit, simulate and benchmark. Audit defaults to `audit`. Record both seed and date to reproduce a finding.

## Automate checks

Use `--json` on inspection commands. Graph becomes a JSON string. Preview already emits JSON. Simulation and benchmark emit one object per entry with `entry`, `steps`, `bytes` and `elapsed`. Audit emits a report including findings, resource counts and reachability.

Exit 0 means success. Audit returns 1 for errors or, with `--strict`, any finding. Other command errors return 2. [Interpret audit results](scenarios/testing.md).

## Review deployment defaults

Run `utgard diagnostics --shape auto --seed demo --json` to inspect example routes, the chosen envelope and warnings. The CLI defaults to `--shape classic`. Use `data`, `result` or `auto` to preview alternatives. Check `engine.Warnings()` for your actual Go configuration.
