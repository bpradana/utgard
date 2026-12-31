# Read an event

`Event.Kind` describes an outcome. `Event.Signals` lists [newly crossed thresholds](../investigations/behavioral-signals.md). A request can generate more than one event.

| Kind | Meaning |
|---|---|
| `discovery` | An entry started or reused a journey at depth 0 |
| `exploration` | A continuation at depth 1 or 2 |
| `sustained_exploration` | Depth 3 through 9 |
| `deep_exploration` | Depth 10 or greater |
| `invalid_reference` | Unreadable, incompatible or unrecognized continuation |
| `expired` | The link lifetime elapsed |
| `method_not_allowed` | Unsupported method on a reserved path |
| `rate_limited` | Client or engine admission failed. Inspect `BudgetReason`. |
| `render_failed` | A response failed to render, exceeded budget or ended in a server error |
| `honeytoken_used` | A submitted credential matched a stored origin |
| `token_store_failed` | Token issuance or recognition failed |
| `link_store_failed` | A short link or journey could not be saved or retrieved |
| `state_failed` | A temporary decision could not be saved |
| `history_failed` | Shared history or window access failed |
| `history_dropped` | Tracking capacity was unavailable |

Request events use the request start timestamp. Investigation history uses completion time. Decoy events carry method, status, duration and bytes. Some failures occur before scenario or journey selection. Token and storage events may lack HTTP fields. A zero status on such an event is not an HTTP response.

The alerts worker can send `first_exploration` even when `Event.Signals` is empty. This notification tracks the first successful GET continuation per client and journey. `JourneyExpires` gives the journey deadline when available.

Use `Journey`, `Step`, `Parent` and `Edge` to [trace a path](../investigations/reconstructing-journeys.md). Use `ClientID` for host identity. Avoid per-client metric labels. [Choose an observer](../observability.md).

## Evidence at detection time

`Event.ClientRef` is the opaque result of `engine.ClientRef(id)` for an identified visitor. `Event.Behavior` captures counts, measurement quality and active evidence without sampled journey IDs. `Evidence.Elapsed` measures the span between the first and last qualifying pagination visits at second resolution. Zero means no positive span is available.

A notifier receives the matching measurement in `Alert.Evidence`, its priority in `Severity` and a suggested next step in `Guidance`. Use `Alert.Signal` to identify the detection. The queued event omits client ID, user agent, route, offered destinations, signal lists and the full evidence list. Ordinary event observers still receive the original event.
