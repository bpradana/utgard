# Changelog

## v1.0.0-rc.3

- **Envelopes.** `HostProfile.Envelope` puts constant fields such as `code` and `message` around lists and single records, and `Decoy.EnvelopeFields` replaces them for one decoy. [How to use it](docs/matching-your-api.md#fields-around-every-answer)
- `ListShape.Pages` names the number of pages, such as `meta.total_pages`.
- **Lost critical events have their own counter:** `Stats().DroppedCritical`, with a metric for Prometheus and OpenTelemetry and an alert rule.
- `Event.Method` is a known HTTP method or `other`. Before, a visitor could put any text into your logs.
- `utgard learn` finds envelopes, wrapped records and the number of pages.
- The docs explain why `go get` can miss an adapter when `GOPRIVATE` is set, and recommend a separate Redis.

## v1.0.0-rc.2

- **Undo a block.** `Engine.Release` lets one client back in, and `Engine.SetEnforcement` stops or restarts all blocking. Both reach every replica through the shared store.
- **`key_shared_across_clients` is no longer critical,** and its alert is High. Every visitor sees the same key on a record, so two clients with one key can be strangers. `decoy_key_used` stays critical.
- **Alerts are grouped by client,** not by decoy key. A second client with the same key gets its own critical alert, and no longer waits 15 minutes behind the first one.
- Responses with a decoy key, trap responses and refusals of blocked clients carry `Cache-Control: no-store`. Before, a CDN could serve one visitor's 403 to everyone.
- The stored format of decisions changed. Update all replicas together, or active blocks are not shared until they are.
- **Throttling works as documented.** Each new signal used to give a throttled client another burst. Now it keeps what is left of its budget.
- `New` rejects decoys whose keys no visitor can reach, and names them.
- `utgard learn` leaves out names with digits, reports unusual names, and has a `--strict` mode. Before, a name that was data, such as a user name, could end up in the profile. If you made a profile with `v1.0.0-rc.1`, check its `errors` and `list`.
- **Clearer docs.** Every install command names a version, because Go does not pick a release candidate by itself. New pages on [frameworks](docs/frameworks.md) and [performance](docs/performance.md), a tutorial on one page, steps for an alert and for production, and a security model.

## v1.0.0-rc.1

The first release candidate of v1.

- **One `Config`.** You list each decoy path yourself, and there are no default routes.
- **Decoy keys.** A decoy can show a fake API key on each record, and a key can unlock another decoy. Using one raises a critical event, on real routes too.
- **Encrypted record IDs** work on every replica without a store.
- **Host profiles** copy the envelope, field style, ID format, headers and errors of your API. `utgard learn` writes one from saved responses.
- **Eight signals** with fixed thresholds.
- **Failure rules.** Requests for real routes go on when a check in Utgard fails. Alerts and Redis work outside the request.
- **A small core** with one dependency. Adapters, integrations, the `utgard` command and the company simulation `orgsim` are separate modules.
- **Experimental:** `arcade`, a puzzle that gives a decoy key as its prize.
