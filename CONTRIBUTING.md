# Contribute to Utgard

For a small change to the core, run `GOWORK=off go test ./...` from the repository root with Go 1.25 or later. For an adapter, integration or full check, use the Go 1.26 workspace.

## Set up a checkout

Review [.mise.toml](.mise.toml) and the [hook configuration](.pre-commit-config.yaml) before trusting them.

```sh
mise trust
mise install
mise run tools
mise run check
```

The tools task initializes an ignored go.work if absent and installs the Git hook. The first hook run downloads dependencies. Hooks check structured files, whitespace, conflicts, file size, secrets and Go code.

Without mise, use these commands in a fresh checkout. If you already have a workspace, inspect it and add missing modules with `go work use`.

```sh
go work init . adapters/* integrations/*
go work edit -replace github.com/bpradana/utgard@v0.2.0=.
go test -race ./... ./adapters/* ./integrations/*
go vet ./... ./adapters/* ./integrations/*
```

## Prepare a change

Keep nonempty structs multiline with one field per line. Separate type declarations with a blank line, including grouped declarations. Keep comments attached to their declarations. Empty `struct{}` stays compact. Review layout alongside standard formatting.

Add a test that demonstrates the behavior. For scenario changes, check [the graph and generated records](docs/scenarios/testing.md). For documentation, run the examples from the stated directory and verify relative links.

| Run after `mise run` | Purpose |
|---|---|
| `workspace`, `tools` | Prepare the workspace, then optionally install the hook |
| `fmt`, `fmt --check` | Apply gofumpt and goimports or inspect formatting differences |
| `vet` | Run go vet across all modules |
| `lint`, `lint --ci` | Verify configuration and run the full golangci-lint suite |
| `lint --fix` | Apply safe formatting and spelling fixes, then run all rules |
| `test --race --coverage` | Test all modules and write coverage.out |
| `scenarios` | Run deep audit, adaptive simulation, deployment and catalog walks |
| `check --quality` | Run formatting checks, vet, lint, race coverage and scenario checks |
| `check --pre-commit` | Run hooks on tracked files. Some hooks edit whitespace. |
| `security`, `security --vuln` | Run gosec or query the vulnerability database over the network |
| `bench`, `docs` | Benchmark generation or print the Go API |
| `build`, `run`, `install-cli` | Build bin/utgard, serve a local preview or install the CLI |

Keep cyclomatic and cognitive complexity at 8 or less in every function, including tests and benchmarks. Limit functions to 60 lines and 40 statements. Use 120 columns or fewer. Extract domain operations and test helpers when a function does too much. Check the result of automatic changes with `git diff`. The fix task avoids rewriting scoped error checks because that can change variable scope.

Run `mise run check --quality` before submitting. [CI](.github/workflows/ci.yml) also builds and installs the CLI, checks the library scenario, tests the isolated core and fuzzes link and scenario decoding.

## Release order

The [release workflow](.github/workflows/release.yml) consumes existing tags. The examples below illustrate tag names. They do not indicate published versions.

1. Check the core dependency version in every nested module and its workspace replacement. Run the quality checks. Move release notes under an exact heading such as `## v0.1.0` in [CHANGELOG.md](CHANGELOG.md). Without matching notes the workflow generates them.
2. Tag the intended commit with the root version and push that tag first. Wait until the Go proxy resolves it. The core and CLI share one tag.
3. Tag each adapter and integration separately, for example `adapters/fiberv3/v0.1.0` or `integrations/zap/v0.1.0`. Push tags individually. They can point to the same commit. Nested releases run isolated tests and lint and publish module-specific notes.

Current module paths support v0 and v1, including prereleases such as `v0.2.0-rc.1`. To retry, select **Actions → Release → Run workflow** with an existing tag. Published releases are left intact.

The root release packages Linux, macOS and Windows binaries for amd64 and arm64 with documentation, examples and schema. Check the SPDX bills of materials and verify the checksum manifest with `gh attestation verify SHA256SUMS --repo bpradana/utgard`. Compare the downloaded archive's SHA-256 digest with its entry before using it.
