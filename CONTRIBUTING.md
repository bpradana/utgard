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

Each module builds on its own against the core in your checkout, through a `replace` line in its `go.mod`. Without mise, run `GOWORK=off go test ./...` in the directory of each module that you change.

## Prepare a change

Keep nonempty structs multiline with one field per line. Separate type declarations with a blank line, including grouped declarations. Keep comments attached to their declarations. Empty `struct{}` stays compact. Review layout alongside standard formatting.

Add a test that demonstrates the behavior. For scenario changes, run the tests of [orgsim](experimental/orgsim/README.md), which audit every record kind. For documentation, run the examples from the stated directory and verify relative links.

| Run after `mise run` | Purpose |
|---|---|
| `workspace`, `tools` | Prepare the workspace, then optionally install the hook |
| `fmt`, `fmt --check` | Apply gofumpt and goimports or inspect formatting differences |
| `vet` | Run go vet across all modules |
| `lint`, `lint --ci` | Verify configuration and run the full golangci-lint suite |
| `lint --fix` | Apply safe formatting and spelling fixes, then run all rules |
| `test --race --coverage` | Test all modules and write coverage.out |
| `check --quality` | Run formatting checks, vet, lint and race coverage |
| `check --pre-commit` | Run hooks on tracked files. Some hooks edit whitespace. |
| `security`, `security --vuln` | Run gosec or query the vulnerability database over the network |
| `bench`, `docs` | Benchmark the core or print the Go API |
| `pin VERSION` | Prepare the nested modules for a release |
| `build`, `run`, `install-cli` | Build bin/utgard, run the net/http example or install the CLI |

Keep cyclomatic and cognitive complexity at 8 or less in every function, including tests and benchmarks. Limit functions to 60 lines and 40 statements. Use 120 columns or fewer. Extract domain operations and test helpers when a function does too much. Check the result of automatic changes with `git diff`. The fix task avoids rewriting scoped error checks because that can change variable scope.

Run `mise run check --quality` before submitting. [CI](.github/workflows/ci.yml) also builds the CLI, fuzzes the decoders, and tests core without the optional modules.

## Writing docs

People read these pages when they are busy, or worried. Lead with what the reader wants to do, use short sentences and show real output. CI compiles every Go example that starts with `package`, and `go test .` at the root checks that:

- relative links and their headings exist,
- JSON examples are valid. Mark shortened output as `text` instead,
- every install command names the same released version,
- `docs/getting-started.md` shows exactly the program in `examples/tutorial`.

Run the commands yourself before you write down their results. Say what Utgard *does*, and avoid words such as "always", "guaranteed" and "undetectable".

## Release order

Every module has its own tag, and the core comes first. The [release workflow](.github/workflows/release.yml) starts when a tag arrives.

1. Run `mise run check --quality`. Put the new version in all install commands of the docs, and remove the notes "new after …". Move the notes in [CHANGELOG.md](CHANGELOG.md) under a heading with the exact version, such as `## v1.0.0`.
2. Tag the core, such as `v1.0.0`, and push the tag. Wait until `go list -m github.com/bpradana/utgard@v1.0.0` finds it.
3. Run `mise run pin v1.0.0`. It removes the `replace` lines and requires the published core. Commit this.
4. Tag that commit once for each module and push the tags one at a time: `adapters/gin/v1.0.0`, `integrations/redis/v1.0.0`, `cmd/utgard/v1.0.0` and so on. Modules in `experimental` stay at v0, such as `experimental/orgsim/v0.1.2`.
5. Revert the commit of step 3, so that development uses the core in the checkout again.
6. Run `mise run try-published`. It builds the examples of all READMEs in empty directories, with the published modules, exactly as a reader does.

The workflow refuses a module that still has a `replace` line. To try again, select **Actions → Release → Run workflow** with the existing tag. It never changes a published release.

The `cmd/utgard` release has binaries for Linux, macOS and Windows, with bills of materials and a signed checksum file. To check a download, run `gh attestation verify SHA256SUMS --repo bpradana/utgard` and compare its SHA-256 sum.
