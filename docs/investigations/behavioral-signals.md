# Read a signal

A signal is a measurement worth reviewing. Look at `Summary.Evidence` for its count, threshold, window and available journey examples. A sample can contain up to eight journey IDs. Some counters have no journey examples.

| Signal | Default trigger and example | What else could explain it? |
|---|---|---|
| `first_touch` | One discovery route in 15 min, such as admin | A stale bookmark |
| `broad_discovery` | Three distinct entries in 5 min, such as admin, debug and config | An inventory scan |
| `repeated_discovery` | Five distinct discovery journeys in 5 min, including repeated entry visits | Refreshing a page |
| `cross_scenario` | Three scenarios in 15 min, such as company, HR and messaging | A walkthrough |
| `sustained_exploration` | Depth 3 in 15 min, such as following three links | Manual browsing |
| `deep_exploration` | Depth 10 in 15 min, such as ten successive pages | Automated QA |
| `systematic_enumeration` | Five next links to unseen entities in 15 min | A pagination test |
| `repeated_traversal` | Three revisits in 15 min, including returning to a parent | Browser navigation |
| `focused_exploration` | Five entities within exactly one scenario in 15 min | Checking one catalog |
| `invalid_references` | Five invalid links in 1 min | Old links after deployment |
| `budget_pressure` | Five admission rejections in 1 min | Several users behind one proxy |
| `honeytoken_used` | One issued token submitted in 15 min | A controlled test |
| `cross_client_credential` | One token submitted under a different known reference in 15 min | Session or secret rotation |

`WithOnSignal` receives newly crossed signals. The summary lists currently active ones. `WithThresholds` adjusts routes, journeys, scenarios, sustained depth, deep depth, invalid links and budget counts. Zero fields keep defaults. Deep must be at least sustained.

For example, `utgard.WithThresholds(utgard.Thresholds{Routes: 4})` raises the broad discovery threshold. The event kind and [alert policy](../operations/alerting.md) use separate depth rules.

[Notification examples](../reference/notifications.md) show the default urgency and a first investigation step for each signal. Alert filtering only changes delivery.
