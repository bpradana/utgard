# Changelog

## Unreleased

- Choose from five business profiles, inspect shared records with `audit --deep` and exercise adaptive navigation with `simulate --adaptive`.
- Reconstruct journeys through `Investigate`, `Replay` and `Compare`. Navigation feedback is independent of raw history retention.
- Custom state stores must implement `SaveOrigin` with atomic first-write semantics and expiry. Update Redis and core together.

### Scenario authoring

- Keep the unreleased `utgard/v1` schema. Custom Go renderers now receive `map[string]any` fields. Use `groups` to define shared parent identities and `type` to emit structured values.
- Audit configured routes and follow them with `simulate`. Use `simulate --catalog` to create temporary entry routes.
- Read rolling evidence separately from retained activity. Compare a reused token’s `OriginRef` with `ClientRef` to correlate clients.

### Migration

- Upgrade all replicas together. Legacy signed links return 404. Fresh discoveries issue encrypted links. Scenario revisions and generated UUIDs have changed.
- Check route ownership for every method. Unsupported methods now return 405. JSON and plain text omit scenario and page. XML uses structured elements. Default headers and error bodies have changed.
- Discovery alerts now use a per-client cooldown. Configure client identity before deployment behind a proxy. Use keyed literals for the expanded Metadata, Event and alerts.Policy structs.
- Honeytokens and application-wide response decisions are opt-in. See the [deployment guide](docs/production.md#client-identity-and-response-policy).

### Features

- Share fictional entities and lifecycle dates across scenarios. Declare optional cross-pack destinations instead of cycling through the pack list.
- Limit concurrent generation per client, aggregate journeys and optionally adapt navigation. Store investigation history in memory or Redis using native transactions.
- Add audit and organization commands. The init command now prints its template to stdout.

- Use Cobra for CLI help, argument validation and shell completion. Run `utgard help` to list commands.

- Serve synthetic records in Go with net/http, Fiber v2 and v3, Gin, Echo or Chi.
- Create YAML or JSON scenarios with generated fields and encrypted links. Preview and validate them with the CLI.
- Track traffic with Prometheus, OpenTelemetry, Zap or Zerolog.
- Send Telegram alerts with local or Redis-backed cooldowns.
