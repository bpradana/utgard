# Choose a framework adapter

Use [net/http](../integration.md) directly for standard handlers. Each framework adapter is a separate Go 1.26 module.

[Chi v5](chi.md) · [Echo v5](echo.md) · [Gin](gin.md) · [Fiber v2](fiber-v2.md) · [Fiber v3](fiber-v3.md)

## Middleware or individual routes?

Use `adapter.New(engine)` as middleware to cover the entire application. This lets Utgard recognize honeytokens and apply temporary decisions even on real routes. Mount it before handlers that would consume a decoy request. Keep authentication on your real routes.

Alternatively call `adapter.Register(router, engine)` on the root router to register just the reserved paths. Use one approach per engine. Direct registration inherits the framework's route matching, method handling and earlier middleware. Requests outside those routes skip Utgard entirely.

Check the public prefix and any wildcard routes. Exclude continuation paths from access logs. For automated checks use `testkit.HTTP` with a standard HTTP handler or `testkit.Check` with Fiber's test method. See [what the checks cover](../integration.md).
