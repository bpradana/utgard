# Add Utgard to a Go service

Choose one starting point. The **Utgard checkout** contains the library and the bundled examples. The **application directory** contains your own go.mod. These are different working directories.

| Goal | Start here |
|---|---|
| Run a server without editing an application | [Bundled net/http example](#bundled-nethttp-example) |
| Try an unpublished version in another application | [Local development](#local-development) |
| Depend on a published tag | [Published modules](#published-modules) |
| Copy a complete host program | [Fiber v3 walkthrough](#fiber-v3-walkthrough) |

The core declares Go 1.25. If you use mise in a new checkout, review .mise.toml and run `mise trust` there before invoking its shims. The adapters and Prometheus integration require Go 1.26 or later. Commands assume a POSIX shell. Use a dedicated cryptographically random key from a secret manager in production. Only these examples use OpenSSL to generate a temporary key.

## Bundled net/http example

**Working directory: Utgard repository root.** Run the [example](../examples/nethttp/main.go) with the following command.

```sh
UTGARD_SECRET="$(openssl rand -hex 32)" GOWORK=off go run ./examples/nethttp
```

In another terminal, expect 204 from `curl -i http://127.0.0.1:8080/health` and a fictional organization record from `curl -fsS http://127.0.0.1:8080/api/admin`. Stop the process with Ctrl-C. The example reads UTGARD_SECRET and passes it to WithSecret. The library itself does not load environment variables.

## Local development

**Working directory: your application root.** For the Fiber walkthrough, start with sibling directories named app and utgard. If app is empty, initialize it once with `go mod init example.com/reader`. Use `go env GOWORK` to check for an existing workspace.

If no workspace is active, run these commands in app:

```sh
go work init . ../utgard ../utgard/adapters/fiberv3
go work edit -replace github.com/bpradana/utgard@v0.1.0=../utgard
```

If a workspace already exists, use these commands instead. Absolute paths work even when go.work is in a parent directory, since relative replacement paths resolve from the workspace file.

```sh
root=$(cd ../utgard && pwd -P)
go work use . "$root" "$root/adapters/fiberv3"
go work edit -replace "github.com/bpradana/utgard@v0.1.0=$root"
```

If GOWORK is off, unset it before using either workspace recipe. For net/http alone omit the adapter and the version replacement. For other frameworks substitute the directory in the adapter table below. Keep local paths out of committed module files. A workspace lets you develop against unpublished modules but does not make them available on a clean CI worker.

## Published modules

**Working directory: your application root.** Use this path only after both the core and your adapter have been published. The following commands target the planned v0.1.0 tags. Omit the second command for net/http.

```sh
GOWORK=off go get github.com/bpradana/utgard@v0.1.0
GOWORK=off go get github.com/bpradana/utgard/adapters/fiberv3@v0.1.0
```

After adding the imports, run `GOWORK=off go mod tidy` and `GOWORK=off go test ./...` to verify the application without local replacements.

## Fiber v3 walkthrough

Use the local or published setup above. In an empty example application save this as main.go. For an existing service, adapt the engine construction and middleware order. The final handler deliberately returns 401 so you can see what reaches the application.

```go
package main

import (
	"log"
	"os"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/adapters/fiberv3"
	"github.com/gofiber/fiber/v3"
)

func main() {
	engine, err := utgard.New(
		utgard.WithSecret(os.Getenv("UTGARD_SECRET")),
		utgard.WithScenarios("messaging"),
		utgard.WithRoutes("legacy"),
	)
	if err != nil {
		log.Fatal(err)
	}

	app := fiber.New()
	app.Use(fiberv3.New(engine))
	app.Get("/health", func(c fiber.Ctx) error {
		return c.SendStatus(204)
	})
	// Stand in for an existing auth boundary. Always deny these paths.
	app.Use("/api", func(c fiber.Ctx) error {
		return c.SendStatus(401)
	})
	log.Fatal(app.Listen("127.0.0.1:8081"))
}
```

Start the example from **app** with `UTGARD_SECRET="$(openssl rand -hex 32)" go run .`. In another terminal run these requests.

```sh
base=http://127.0.0.1:8081
curl -i "$base/api/legacy"            # 200, synthetic conversations
curl -i "$base/health"                # 204, application health
curl -i "$base/api/admin"             # 401, default entries were replaced
curl -i "$base/api/v0/resources/bad"  # 404, invalid continuation
curl -i -X POST "$base/api/legacy"    # 401, writes pass through
```

Stop the example with Ctrl-C. In your application, keep the real authentication middleware in place. Reserve the entire continuation namespace as well as discovery paths. Read [the collision checklist](production.md#check-route-ownership) before enabling public routes.

## Customize an existing host

This fragment assumes an existing startup function that returns an error and receives a secret string. Build one engine before accepting requests and reuse it across handlers.

```go
budget := utgard.DefaultBudget()
budget.MaxConcurrency = 8

engine, err := utgard.New(
    utgard.WithSecret(secret),
    utgard.WithBasePath("/api"),
    utgard.WithRoutes("legacy", "legacy/catalog"),
    utgard.WithScenarios("documents", "messaging"),
    utgard.WithBudget(budget),
)
if err != nil {
    return err
}
```

This reserves /api/legacy, /api/legacy/catalog and the /api/v0/resources/ namespace. Route names are relative. The base starts with a slash and has no trailing slash. Check engine.Routes() at startup against literal paths, parameterized routes and wildcard handlers. Keep the public prefix consistent through proxies because generated URLs start at the origin root.

## Choose a mounting style

| Host | Integration | Test example |
|---|---|---|
| net/http | Use engine.Middleware(mux) as the server handler | [Example](../example_test.go) |
| Chi v5 | router.Use(chiadapter.New(engine)) before registering routes | [Chi](../adapters/chi/adapter_test.go) |
| Echo v5 | server.Use(echoadapter.New(engine)) | [Echo](../adapters/echo/adapter_test.go) |
| Gin | router.Use(ginadapter.New(engine)) before registering routes | [Gin](../adapters/gin/adapter_test.go) |
| Fiber v2 | app.Use(fiberv2.New(engine)) | [Fiber v2](../adapters/fiberv2/adapter_test.go) |
| Fiber v3 | app.Use(fiberv3.New(engine)) | [Fiber v3](../adapters/fiberv3/adapter_test.go) |

The five module suffixes are chi, echo, gin, fiberv2 and fiberv3, in table order after net/http. Each adapter is a separate module. Import it from github.com/bpradana/utgard/adapters followed by the lower-case folder name. Alias imports that share the host framework's name. For example, use `ginadapter "github.com/bpradana/utgard/adapters/gin"`.

Middleware calls the next handler for unrelated paths and methods. Place it before application authentication and body capture. If the framework installs access logging by default, exclude the reserved routes there too. Alternatively use the adapter's Register function to mount individual routes. Pass the root router to avoid applying the prefix twice. Direct registration inherits the framework's routing and method-mismatch behavior. Middleware already attached to that router may log the signed paths or return 401 before a decoy runs. Keep the decoy registrations outside authenticated groups and exclude them from access logs. Test both GET and HEAD through the configured router.

For a custom net/http router, engine.Serve(w, r) returns false on a miss without writing a response. Using engine itself as an http.Handler returns 404 on misses. For a different transport, call Handle with a method, query-free path and Accept header. Copy the response headers and status only if handled is true.

## Validate before enabling

1. Confirm that a public entry and one returned continuation work through the actual gateway.
2. Confirm that a malformed continuation gets 404 without reaching authentication or storage.
3. Compare the previous response on a real protected path, a health check and an unknown path.
4. Check HEAD and POST separately. HEAD consumes capacity and emits an event. POST passes through middleware.
5. Verify the host's logs and traces do not store the full continuation path.

For automated checks use [testkit](../testkit/testkit.go) with the default routes and a /real endpoint returning 204. For custom routes, adapt the same assertions to your paths.
