# Choose paths your application can spare

Check your router, gateway, old API versions and internal tools. A route that returns 401 today might protect a real feature. Reserve unused paths only.

Run `utgard routes --json` for the CLI defaults. In your service, inspect `engine.Routes()` after applying options. Check the entire prefix returned by `engine.Prefix()` against wildcard and parameterized routes.

## Map each entry to a scenario

These options belong inside `utgard.New` alongside `WithSecret`.

```go
utgard.WithBasePath("/internal"),
utgard.WithRoutes("settings", "snapshots"),
utgard.WithScenarios("configuration", "backups"),
utgard.WithRouteScenarios(map[string]string{
	"settings":  "configuration",
	"snapshots": "backups",
}),
utgard.WithContinuationPath("records"),
```

Reserve `/internal/settings`, `/internal/snapshots` and `/internal/records/` with all its descendants. Preserve the public path through reverse proxies. Links start at the origin root.

`WithRoutes` replaces the default entries. Names are relative, lowercase, and may contain digits, underscores, hyphens and internal slashes. An entry can end in `.json`. The base starts with a slash. Omit trailing slashes.

By default, entries use the first selected scenario. Standard bindings for `config`, `backups`, `exports` and `debug` can activate extra packs with a preset. An explicit scenario list restricts those automatic bindings to selected names. An explicit route mapping can enable another catalog entry. See [defaults](../reference/defaults.md).

Test both a real protected path and a returned link through the gateway. Never weaken the real handler's access checks to make a demo work.
