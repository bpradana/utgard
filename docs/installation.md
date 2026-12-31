# Set up Utgard

Commands here assume a POSIX shell. Check `go version` first. The core and CLI require Go 1.25 or later. Optional modules and the development workspace require Go 1.26 or later.

## Install v0.2.0

Run these commands inside your application's Go module. Skip the second line if you only need the library.

```sh
go get github.com/bpradana/utgard@v0.2.0
go install github.com/bpradana/utgard/cmd/utgard@v0.2.0
```

Each optional module has its own version. For example, run `go get github.com/bpradana/utgard/adapters/gin@v0.2.0` to use Gin. See the [integration guide](integration.md) to start serving requests.

## Develop from a local checkout

From the repository root, try `GOWORK=off go run ./cmd/utgard --help`. To use the shorter `utgard` command in the guides, run:

```sh
GOWORK=off go install ./cmd/utgard
utgard version
```

A local build may print `(devel)`. If your shell can't find the binary, [check your PATH](troubleshooting.md#command-not-found). You can also replace `utgard` with `GOWORK=off go run ./cmd/utgard` when working from the checkout root.

## Use the library in another project

Suppose `app/` and `utgard/` are siblings. Open a terminal in **app**. For a new empty project, first run `go mod init example.com/reader`. Keep an existing application's module name.

Check `go env GOWORK`. If it prints `off`, run `unset GOWORK` and check again. With no workspace, run `go work init . ../utgard`. With an existing workspace, use `go work use . ../utgard` instead.

For net/http, you're ready to [run the example](integration.md).

## Add optional modules

An adapter or integration has its own go.mod. Its dependency on the core tag must resolve to your checkout. From **app**, set this once per workspace:

```sh
go work edit -replace "github.com/bpradana/utgard@v0.2.0=$(cd ../utgard && pwd)"
go work use ../utgard/adapters/gin
```

Replace the last path with the module you want. Add others with another `go work use`. Run `go list -m` to check that they appear. Keep this workspace local. CI needs the same checkouts.

Check the selected versions with `GOWORK=off go test ./...` before dropping the workspace.
