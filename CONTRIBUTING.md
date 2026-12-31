# Development

The core targets Go 1.25. The development workspace pins Go 1.26.10. Run from the repository root. Review .mise.toml before trusting it.

```sh
mise trust
mise install
mise run tools
mise run check --quality
```

The first tools run creates go.work if absent. It also installs the hook from .pre-commit-config.yaml. The hook checks structured files, whitespace, merge markers, large files, private keys, Go tests, lint and staged secrets. The first hook run downloads its external dependencies. Add new files to Git before testing all hooks.

## Task reference

| Task after mise run | Behavior |
|---|---|
| workspace | Create a local workspace for core, adapters and integrations without replacing an existing workspace |
| tools | Prepare the workspace and install the Git hook after mise install |
| fmt --all | Rewrite Go source with gofumpt and goimports through golangci-lint |
| fmt --check | Print a diff and fail on formatting changes |
| lint | Run go vet across all modules |
| lint --ci | Run golangci-lint v2, including tests |
| test | Run every workspace module's tests |
| test --race --coverage | Enable the race detector and write coverage.out |
| security | Run the gosec analyzer |
| security --vuln | Query the vulnerability database with govulncheck. Requires network access |
| check | Check formatting, vet and test |
| check --quality | Also lint, collect race coverage and simulate all built-in packs |
| check --pre-commit | Run the configured hooks on all tracked files. Whitespace hooks may edit files |
| docs | Print package and exported symbol documentation |
| build | Build bin/utgard |
| run | Start the loopback preview |
| scenarios | Run 10,000 transitions for every embedded pack |
| bench | Report generation time and allocations |

CI runs the quality suite and builds the CLI. It separately exercises the core without the workspace and fuzz-tests references and scenario decoding. The local vulnerability check is separate from the deterministic test suite.

## Workspace without mise

If you already have go.work, inspect it before adding missing modules with go work use. For a fresh checkout use the following commands.

```sh
go work init . adapters/* $(dirname integrations/*/go.mod)
go work edit -replace github.com/bpradana/utgard@v0.1.0=.
go test -race ./... ./adapters/* $(dirname ./integrations/*/go.mod)
go vet ./... ./adapters/* $(dirname ./integrations/*/go.mod)
go run ./cmd/utgard simulate --steps 10000
```

## Release order

For a release, publish the core tag first. Then run GOWORK=off go mod tidy and GOWORK=off go test ./... inside each nested module against the published core version. Commit the checksums before tagging each adapter and integration with its module directory prefix, for example adapters/fiberv3/v0.1.0.
