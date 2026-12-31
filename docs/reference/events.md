# Read an event

`Event.Kind` describes an outcome. `Event.Signals` lists [newly crossed thresholds](../investigations/behavioral-signals.md). A request can generate more than one event.

| Kind | Meaning |
|---|---|
| `discovery` | An entry started a journey at depth 0 |
| `exploration` | A continuation at depth 1 or 2 |
| `sustained_exploration` | Depth 3 through 9 |
| `deep_exploration` | Depth 10 or greater |
| `invalid_reference` | Unreadable, incompatible or unrecognized continuation |
| `expired` | The link lifetime elapsed |
| `method_not_allowed` | Unsupported method on a reserved path |
| `rate_limited` | Client or engine admission failed. Inspect `BudgetReason`. |
| `render_failed` | A response failed to render, exceeded budget or ended in a server error |
| `honeytoken_used` | A submitted credential matched a stored origin |
| `state_failed` | A temporary decision could not be saved |
| `history_failed` | Shared history or window access failed |
| `history_dropped` | Tracking capacity was unavailable |

Decoy events carry method, status, duration and bytes. Some failures occur before scenario or journey selection. Token and storage events may lack HTTP fields. A zero status on such an event is not an HTTP response.

Use `Journey`, `Step`, `Parent` and `Edge` to [trace a path](../investigations/reconstructing-journeys.md). Use `ClientID` for host identity. Avoid per-client metric labels. [Choose an observer](../observability.md).
