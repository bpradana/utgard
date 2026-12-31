# Development

The core targets Go 1.25. The development workspace pins Go 1.26.10. Run from the repository root. Review .mise.toml before trusting it.

```sh
mise trust
mise install
mise run tools
mise run check --quality
```

The first tools run creates go.work if absent. It also installs the hook from .pre-commit-config.yaml. The hook checks structured files, whitespace, merge markers, large files, private keys, Go tests, lint and staged secrets. The first hook run downloads its external dependencies. Add new files to Git before testing all hooks.

## Go declaration layout

Keep nonempty structs multiline, including single-field and anonymous structs. Put a blank line between type declarations, including inside grouped declarations. Keep documentation comments attached to their type. Empty `struct{}` values stay compact.

Use `mise run fmt` for gofumpt and goimports. Check the declaration layout during review.

## Task reference

| Task after mise run | Behavior |
|---|---|
| workspace | Create a local workspace for core, adapters and integrations without replacing an existing workspace |
| tools | Prepare the workspace and install the Git hook after mise install |
| fmt --all | Run gofumpt and goimports across all modules |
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
| build | Build `bin/utgard` in the checkout |
| install-cli | Install `utgard` in your Go binary directory |
| run | Start the loopback preview |
| scenarios | Run 10,000 transitions for every embedded pack |
| bench | Report generation time and allocations |

CI runs the quality suite and builds the CLI. It separately exercises the core without the workspace and fuzz-tests references and scenario decoding. The local vulnerability check is separate from the deterministic test suite.

## Workspace without mise

If you already have go.work, inspect it before adding missing modules with go work use. For a fresh checkout use the following commands.

```sh
go work init . adapters/* integrations/*
go work edit -replace github.com/bpradana/utgard@v0.1.0=.
go test -race ./... ./adapters/* ./integrations/*
go vet ./... ./adapters/* ./integrations/*
go run ./cmd/utgard simulate --steps 10000
```

## Release order

A release starts with a Git tag. The [Release workflow](.github/workflows/release.yml) reads existing tags. It never creates them or updates `go.mod` for you.

| Tag example | What ships |
|---|---|
| `v0.1.0` | Go library and `utgard` CLI, with downloadable archives |
| `adapters/fiberv3/v0.1.0` | Fiber v3 adapter with its own installation command and release notes |
| `integrations/zap/v0.1.0` | Zap integration with its own installation command and release notes |

The CLI lives in the root module. It uses the root tag. Every `go.mod` under `adapters/` or `integrations/` has its own tag. You can release one module independently or point all 12 tags at the same commit.

### Release the core and CLI

1. Run `mise run check --quality`. Move the relevant changelog entries under a heading matching the tag exactly, such as `## v0.1.0`. Otherwise GitHub generates notes.
2. For a coordinated release, check the core version in each dependent `go.mod` and the version replacement in `.mise.toml`. Update them if the modules require a newer core. Commit the release changes.
3. Tag the release commit and push the root tag first. Wait for the core to resolve through your Go proxy before pushing dependent module tags.

```sh
git tag v0.1.0
git push origin v0.1.0
```

The workflow tests the core in isolation, runs the workspace checks and builds Linux, macOS and Windows archives for amd64 and arm64. Each archive has an SPDX software bill of materials. The release includes `SHA256SUMS` and a signed provenance bundle. On a machine with the GitHub CLI, verify the downloaded manifest with `gh attestation verify SHA256SUMS --repo bpradana/utgard` and compare your archive’s SHA-256 digest with its entry.

### Release an adapter or integration

For example, to publish Fiber v3 from the same commit as the core, run the following from the checkout after the core tag is available.

```sh
git tag adapters/fiberv3/v0.1.0 v0.1.0
git push origin adapters/fiberv3/v0.1.0
```

Repeat for the modules you want to release. Push tags individually so every workflow starts. For a standalone update, tag the new module commit instead. Each module gets tests and lint with `GOWORK=off` and release notes scoped to its directory. Module releases keep the latest CLI download unchanged.

### Retry or test a release

Use **Actions → Release → Run workflow** and enter an existing tag. A retry leaves existing published releases intact. Tags such as `v0.2.0-rc.1` create prereleases. Current Go import paths support v0 and v1.

For a local smoke test, run `mise run build`, then `./bin/utgard preview --scenario messaging`. The [package job](.github/workflows/release.yml) shows how each archive is built and checked.
