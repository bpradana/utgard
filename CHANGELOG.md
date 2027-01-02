# Changelog

## Unreleased

- **Undo a block.** `Engine.Release` lets one client back in, and `Engine.SetEnforcement` stops or restarts all blocking. Both reach every replica through the shared store.
- **`key_shared_across_clients` is no longer critical,** and its alert is High. Every visitor sees the same key on a record, so two clients with one key can be strangers. `decoy_key_used` stays critical.
- Responses with a decoy key, trap responses and refusals of blocked clients carry `Cache-Control: no-store`. Before, a CDN could serve one visitor's 403 to everyone.
- The stored format of decisions changed. Update all replicas together, or active blocks are not shared until they are.
- **Throttling works as documented.** Each new signal used to give a throttled client another burst. Now it keeps what is left of its budget.
- `New` rejects decoys whose keys no visitor can reach, and names them.
- `utgard learn` leaves out names with digits, reports unusual names, and has a `--strict` mode. Before, a name that was data, such as a user name, could end up in the profile. If you made a profile with `v1.0.0-rc.1`, check its `errors` and `list`.

## v1.0.0-rc.1

A new and smaller design. It is not compatible with v0.2.0. [Read the migration guide](docs/migration-v1.md).

- **One `Config`** replaces 50 options. You list each decoy path yourself, and there are no default routes.
- **Decoy keys.** A decoy can show a fake API key on each record, and a key can unlock another decoy. Using one raises a critical event, on real routes too.
- **Encrypted record IDs** replace generated UUIDs and stored links. They work on every replica without a store.
- **Host profiles** copy the envelope, field style, ID format, headers and errors of your API. `utgard learn` writes one from saved responses.
- **Eight signals** with fixed thresholds replace journeys and investigations.
- **Failure rules.** A problem in Utgard never keeps a request from your application. Alerts and Redis work outside the request.
- **Smaller core** with one dependency. The `utgard` command and the company simulation `orgsim` are separate modules.
- **New and experimental:** `arcade`, a puzzle that gives a decoy key as its prize.

## v0.2.0

- Generated organization and partner names now use paired surnames. Set an explicit organization name to keep it stable across upgrades. Marketplace and export definitions changed, so issue fresh links for those scenarios.
- HR and email timestamps now respect employment dates. Export jobs and files share a format and completion time.
- Link storage failures now raise High alerts. Failed responses mapped to HTTP 200 no longer count as successful exploration.

- Some errors from alert shutdown, Redis and Prometheus now include operation details. Use `errors.Is` or `errors.As` when checking underlying errors.

- Configure one shared organization with variable team sizes, career events, business record counts and conversation topics. Check the coverage matrix before rollout.
- Zap and Zerolog now emit `client_ref` in place of `client_id`. Slog clears the host identifier and user agent. Update log queries and dashboards before upgrading.
- Credential observations no longer inflate request totals. HEAD requests add no delivered pages. Review investigation counts and gaps when comparing historical measurements.

- Run `utgard serve --scenario messaging --observe` to observe two local visitors with JSON events and console notifications.
- The alerts worker now sends `first_exploration` at Warning on the first successful GET continuation per client and journey. Review explicit signal lists before upgrading. Keep deep exploration as a separate milestone.
- Check for a missing `next` link at the end of finite collections.

- Review active journeys before upgrading. Changed scenario revisions can invalidate old links. Historical activity now follows the organization's business calendar.
- Custom JSON and text renderers take precedence in every profile. Accept negotiation supports repeated fields, quality weights and wildcards.
- Local history appends no longer copy every retained record. Replay uses prior activity when classifying revisits. Dropped history marks measurements incomplete.
- Update the development toolchain to Go 1.27.5 and the Fiber compression dependencies to Brotli 1.2.7 and Compress 1.20.2.

## v0.1.0

### Serving fictional APIs

- Embed Utgard with net/http, Chi, Echo, Gin or Fiber v2 and v3. Configure paths, headers, errors, renderers and client budgets.
- Choose from 32 scenarios and five company profiles. Share identities, model business dates and define typed fields and parent groups in `utgard/v1` YAML or JSON.
- Use the Cobra CLI to preview records, inspect a company, audit relationships and simulate journeys. `init` prints a starter to stdout. `simulate --catalog` exercises each scenario directly.

### Observing visits

- Notifications include measured evidence, client references and recommended checks. Configure severity and signal filters, with reserved capacity for critical alerts. Update custom notifiers to read `Alert.Signal` and `Alert.Evidence`, and review the new suppression metrics.

- Review evidence across journeys with rolling summaries, `Investigate`, `Replay` and `Compare`. Optionally adapt navigation using recent feedback.
- Recognize copied synthetic credentials, compare issuer references and opt into temporary application-wide responses.
- Connect Prometheus, OpenTelemetry, Zap, Zerolog and Telegram. Share cooldowns, history, rolling measurements and decisions through Redis.

### Updating an earlier checkout

- Coordinate replica upgrades. Plaintext signed links now return 404. Short links use bounded local storage by default. Share them with Redis or enable stateless encrypted URLs. Identified visitors reuse a journey for 15 minutes per entry. Generated UUIDs and scenario revisions changed.
- Check every method on reserved paths. Unsupported methods return 405. JSON and plain text omit scenario and page. XML uses structured elements. Review headers and errors.
- Renderers receive `map[string]any` fields. Use keyed literals for `Metadata`, `Event` and `alerts.Policy`. Configure client identity for per-client discovery cooldowns.
- Upgrade Redis integration and core together. Configure independent link, honeytoken and decision stores. Tokens are stable per client and entry.
- Reserve exact paths explicitly with `WithRoutes` or `WithDefaultRoutes`. Review startup warnings and the selected response profile with `utgard diagnostics`.
- Configure a trusted identity before enabling active responses. Rejected entry methods except OPTIONS count toward discovery alerts. IPv6 addresses are grouped by /64.
