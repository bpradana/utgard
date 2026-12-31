# Configure a Go engine

Pass options to `utgard.New` once, check the error, and reuse the engine. Run `go doc -all .` in the checkout for signatures. [Default values](defaults.md) are listed separately.

| Task | Options |
|---|---|
| [Encrypt and expire links](../operations/secret-rotation.md) | `WithSecret` (required), `WithPreviousSecret`, `WithJourneyTTL`, `WithJourneyReuse`, `WithLinkStore`, `WithStatelessLinks` |
| [Reserve paths](../guides/choosing-routes.md) | `WithDefaultRoutes`, `WithBasePath`, `WithRoutes`, `WithContinuationPath`, `WithRouteScenarios` |
| [Choose content](../scenarios/built-in-scenarios.md) | `WithPreset`, `WithScenarios`, `WithScenarioFS` |
| [Generate fields](../scenarios/custom-generators.md) | `WithGenerator`, `WithEmailDomain` |
| [Define a company](../organization/profiles.md) | `WithOrganizationProfile`, `WithOrganization`, `WithOrganizationFS`, `WithOrganizationSeed` |
| [Control time](../organization/business-calendar.md) | `WithClock`, `WithReferenceTime` |
| [Simulate locally](../cli.md) | `WithPreviewSeed` for offline use only |
| [Format output](../guides/customizing-responses.md) | `WithResponseProfile`, `WithWarningHandler`, `WithRenderer`, `WithHeaders`, `WithResponseHook` |
| [Limit generation](../operations/resource-limits.md) | `WithBudget`, `WithClientLimit`, `WithClientConcurrency` |
| [Observe events](../observability.md) | `WithObserver` |
| [Group activity](../guides/client-identity.md) | `WithClientID`, `WithTrustedProxies`, `WithIPPrefixes` |
| [Retain investigations](../investigations/history-and-retention.md) | `WithHistoryLimits`, `WithInvestigationStore` |
| [Detect patterns](../investigations/behavioral-signals.md) | `WithThresholds`, `WithOnSignal` |
| [Choose related links](../guides/adaptive-behavior.md) | `WithAdaptiveBehavior`, `WithNavigationPolicy` |
| [Recognize fake credentials](../guides/honeytokens.md) | `WithHoneytokens`, `WithCredentialHeaders`, `WithCredentialQueryParams`, `WithHoneytokenStore` |
| [Apply decisions](../guides/active-responses.md) | `WithOnHit`, `WithAllowlist`, `WithDelayLimit`, `WithDecisionStore`, `WithStoreLimits` |

Options apply in order. Repeating a setter such as `WithRoutes` replaces its previous list. Register distinct generator or renderer names separately. Start with `DefaultBudget()` when adjusting a single budget field.

## Notification settings

Configure `alerts.Config` separately from engine options. See [signal selection, minimum severity and priority overrides](../operations/alerting.md#choose-what-reaches-your-team).
