# From v0.2.0 to v1

v1 is a new design. It has no compatibility layer: configuration, links, tokens and stored state of v0.2.0 do not work with it. The old code remains in git at commit `7619a9f`.

## What replaces what

| v0.2.0 | v1 |
|---|---|
| `New(opts ...Option)` with 50 `With…` options | `New(Config)` |
| `WithRoutes`, `WithDefaultRoutes`, presets, base path | `Config.Decoys` with exact paths. There are no default routes. |
| Links under `/api/v0/resources/` with a link store | Normal paths such as `/api/admin/users/{id}`. IDs decode without a store. |
| `WithHoneytokens`: one token for each client | `Decoy.Issues` and `Decoy.Requires`: one key for each record and 30 days |
| `WithPreviousSecret` | `Config.PreviousSecrets` |
| Response profiles, renderers, headers and response hooks | `HostProfile`. `utgard learn` writes one from saved responses. |
| `WithObserver`, `Multi`, `Slog` | `Config.Observer`. Call several observers from one `ObserverFunc`. |
| `WithClientID`, `WithTrustedProxies`, `WithIPPrefixes` | `Config.Identify`. Without it, the client is the peer address. |
| `WithOnHit`, `WithAllowlist` | `Config.Decide` |
| `WithClientLimit`, `WithClientConcurrency`, budgets | Decoys are cheap, so they have no limits. Return `Throttle` or `Block` from `Decide`. |
| Decision, token and investigation stores | `Config.Store`, for tracking and decisions only |
| `WithThresholds`, `WithOnSignal`, client summaries | Signals with fixed thresholds. Each is an `Event`. |
| `alerts` policies, summaries and shared cooldowns | The smaller `alerts` package. Cooldowns are local to a replica. |
| `WithOrganization…`, `WithScenarioFS`, `Audit`, `DeepAudit` | The separate module `experimental/orgsim` |
| Adapter `Register` | Adapter `New` with the framework's `Use` |
| `redis.Store{Client: client}` | `redis.New(redis.Config{Client: client, Prefix: "…"})` |
| `otel.New(otel.Config{…})`, `otel.NewMeterProvider` | `otel.New(provider)`, metrics only. Create the provider with the OpenTelemetry SDK. |
| `telegram.Client.Destination` | None. Alert limits are local to a replica. |
| `utgard` commands `serve`, `preview`, `simulate`, `audit`, `diagnostics`, `organization`, `list`, `generators`, `graph`, `routes`, `schema`, `init`, `version` | `utgard learn` and `utgard --version`. The command is now its own module. |

## Removed without a replacement

- **Journeys and adaptive navigation:** journey tokens, `next`, `related`, `recent` and `previous_day` links, journey reuse and expiry, interest scores, `WithAdaptiveBehavior` and `WithNavigationPolicy`.
- **Investigations:** `Investigate`, `Replay`, `Compare`, `ClientHistory`, `ClientSummary`, evidence and parent steps.
- **Delays:** `WithDelayLimit` and the delay action. v1 never holds a connection open.
- **Extra formats:** XML, CSV, HTML, plain text and OpenAPI, custom renderers and content negotiation. v1 serves JSON with the media types of the host profile.
- **Framework-neutral calls:** `Handle`, `HandleWithMetadata`, `Serve` and the `testkit` package. v1 has `Middleware`. The adapters share the suite in `internal/adaptertest`.
- **Custom generators:** `WithGenerator`, and the `city` and `company` generators. Implement `Source` instead.

## Changes in log fields and metrics

Names changed with the events, so update dashboards and alert rules. The README of each [integration](../integrations) lists the new names. The old latency, size, depth and in-flight metrics have no successor.

## Changes in `orgsim`

- Each entity is one record kind. `marketplace.orders` and `fulfillment.orders` are both `order`, and `fulfillment.parcels` and `shipments.parcels` are both `parcel`. The 92 resources became 90 kinds.
- Every collection has an end. v0.2.0 had endless pages and a copy of each page for earlier days.
- Scenario files have no `entry`, `relations`, `related` or `id`. These described links and IDs, which core handles now. `fields` refer to other records with the `uuid` generator.
- A `json` value must be a scalar or a list. In the configuration scenario, `retry_policy` became `retry_attempts` and `retry_jitter`. An invoice lists `item_ids` instead of copies of its items.
- Email addresses come from the person's name, such as `damaris.howell@…`. A repeated name gets a number. v0.2.0 used the start of the record's UUID.
- The default email domain is the company name under `.internal` instead of `example.invalid`, which gave the decoy away.
- Activity now continues up to the reference time. v0.2.0 stopped two years after the company was established.
- The audit no longer checks UUIDs, links, renderers and reachability, because `orgsim` has none of these. It now checks that every reference exists.

## Removed tests

Every test below was removed with the v0.2.0 code. Tests with a v1 successor name it.

### Simulator: moved to `experimental/orgsim`

| v0.2.0 test | v1 |
|---|---|
| `TestProfilesDeep`, `TestDeploymentCoverage` | `TestEveryProfileAndSeedIsConsistent`, with 25 seeds instead of 10 |
| `TestBusinessContradictions`, `TestAuditFailures` | `TestAuditFindsContradictions`, `TestAuditReportsBadRecords` |
| `TestCompanySettings`, `TestInvalidCompany` | `TestCompanySettings`, `TestInvalidOrganization` |
| `TestSmallWorkforce`, `TestSmallCompanyOwnership` | `TestSmallCompany` |
| `TestConnectedWorkflowHistory`, `TestLinkedTimeline`, `TestExportLifecycle` | `TestWorkflowsAreOrdered` |
| `TestEmploymentTimeline`, `TestPersonnelHistory`, `TestMailboxTenure` | `TestEmployment` and `DeepAudit` |
| `TestBusinessCalendar`, `TestArchiveDates` | `TestBusinessCalendar`, `TestStatusesFollowTheClock`; the audit requires `archived_at` |
| `TestSharedWorld`, `TestReorderedScenarios` | `TestReplicasAgree`; the audit compares shared values |
| `TestGroupedNavigation`, `TestCompanyRoundTrip` | `TestCollectionsAreFiniteAndReferencesResolve`; the audit checks conversations |
| `TestFakerCatalog`, `TestFakerScenario`, `TestMuseumJourney` | `TestSchemaListsEveryGenerator`, `TestFakerIsStable`, `TestCustomScenario`, `TestExamples` |
| `FuzzScenario`, `BenchmarkCompany`, `BenchmarkGenerate` | `FuzzLoadScenario`, `BenchmarkRecord` |
| `TestEarlierBusinessDays`, `TestDailyConversation` | None. Dated copies of records are gone. |
| `TestAuditRenderedLinks`, `TestAuditRendererCannotRewriteExpectations` | None. Renderers and links are gone. |
| `TestMessagingJourney`, `TestCommerceJourney` | None. Journeys are gone. |

### Engine: covered by new core tests

| v0.2.0 test | v1 |
|---|---|
| `TestAll`, `TestHTTP`, `TestMiddleware`, `ExampleNew` | `TestListAndRecordAgree`, `TestMethods`, `examples/nethttp` |
| `TestUUID`, `FuzzReference`, `TestShortReferences` | `recordid`: `TestVectors`, `TestDecodeRejects`, `FuzzDecode` |
| `TestSecurity`, `TestLogPrivacy`, `TestMetadataIsolation` | `assertNoSecrets` in the event tests, `TestReplicasAgreeAndSecretsRotate` |
| `TestPassthrough` | `TestRealRequestsDoNotAllocate` |
| `TestExplicitOwnership`, `TestRouteStability`, `TestInvalidConfig` | `TestNewRejects`, `TestRoutesAndWarnings`, `route`: `TestMatch` |
| `TestProfile`, `TestCustomEnvelope` | `TestListShapes`, `TestErrorResponses`, `TestProfileRejects`, `TestDecoysMatchTheHost` |
| `TestGuard`, `TestCredentialForms`, `TestOperatorCredentialOrigin`, `TestImmutableOrigin` | `TestKeyChain`, `TestKeyLocations`, `TestEachRecordShowsItsOwnKey`, `TestRealRouteRejectsTheKey` |
| `TestProxyIsolation`, `TestPeerIdentity` | `TestDefaultClientGroupsIPv6Networks`, `TestUnidentifiedClientsAreNeverBlocked`. v1 does not read proxy headers; `Identify` decides. |
| `TestHistoryFallback`, `TestWindowFailureRetainedAfterRecovery` | `TestBrokenStoreFallsBackToLocalTracking` |
| `TestClientCapacity`, `TestOperatorTrackingSaturation`, `TestOperatorSeenCap`, `TestOperatorExpiryAtCapacity`, `TestStateLifetime` | `track`: `TestMillionClientsStayWithinTheLimit`, `TestLRUEvictsTheOldestEntry`, `TestMemorySetsExpire` |
| `TestRejectedDiscovery`, `TestBehaviorAndAdaptation` | `TestNonsensePathFollowedByGuesses`, `TestSlowVisitsAreOneExploration` |
| `BenchmarkObservation`, `BenchmarkConcurrentInvestigation` | `BenchmarkRealRequest`, `BenchmarkAddWithEviction` |
| `TestConcurrent` | `TestConcurrentRequests` |

### Engine: the feature is gone

| Feature | Tests |
|---|---|
| Link and token stores | `TestLinkEviction`, `TestTokenPressure`, `TestProfilesAndExpiry`, `TestSignalAfterScenarioExpiry`, `TestSuppressedCredential` |
| Budgets, rate limits and delays | `TestBudget`, `TestFlood`, `TestDelay`, `BenchmarkRateLimitedHistory` |
| Investigations, windows and replay | `TestInvestigationBranches`, `TestPolicyAndHistoryPressure`, `TestWindowOutlivesHistory`, `TestWindowAndReplaySameCompletionTime`, `TestOperatorReplayPriming`, `TestOperatorQualifiedEdge`, `TestLateWindowUpdate`, `TestBurstPreservesNavigation`, `TestCredentialObservationDoesNotAddNavigation`, `TestAnonymousUndeliveredOffers`, `TestHEADIsNotContentDelivery`, `TestFailureMappedToSuccess` |
| Renderers, negotiation and hooks | `TestOperatorRendererPrecedence`, `TestNegotiationAndMethodBounds`, `TestInvalidHookStatus`, `TestStatusOnlyHookSuppressesToken`, `TestResponseDecisions`, `TestOpenAPIProfiles`, `TestMergeVary` |

### Alerts

| v0.2.0 test | v1 |
|---|---|
| `TestPolicies`, `TestFirstTouch`, `TestFirstExploration` | `TestEachSignalHasASeverity` |
| `TestFilters` | `TestFilters` |
| `TestBehaviorCooldown`, `TestFailureDoesNotClaimFollow` | `TestCooldownGroupsAnOperation`, `TestFailedAlertIsNotSuppressed` |
| `TestReservedCapacity`, `TestIndependentQuotas` | `TestCriticalAlertsHaveTheirOwnLimit` |
| `TestDrain` | `TestCloseDeliversQueuedAlerts` |
| `TestBadCallbacks` | `TestStuckNotifierDelaysNobody` |
| `TestConcurrentObservation` | `TestConcurrentEvents` |
| `TestFullStandardQueueAndTokenFallback`, `TestRejectedEntry`, `TestBoundaryAggregation`, `TestFixedExpiry`, `TestFollowCapacityIsolation`, `TestFullFollowPoolPreservesCounterState` | None. They cover traffic summaries, budget events and the follow-up store, which are gone. |

### Command

| v0.2.0 test | v1 |
|---|---|
| `TestCLI`, `TestInvalidCLI` | `TestLearnWritesAProfile`, `TestRunRejects` |
| `TestObservation`, `TestFiniteWalk` | None. `serve` and `simulate` are gone. |

### Adapters and integrations

| v0.2.0 test | v1 |
|---|---|
| `TestAdapter` of each adapter | `TestAdapter`, which runs the shared suite |
| `TestRegistered` of each adapter | None. `Register` is gone. The suite checks encoded paths. |
| `TestSplitForwardedHeaders` of both Fiber adapters | The suite sends a repeated header to `Identify`. Merging `Vary` is gone with content negotiation. |
| Redis `TestCoordination` | `TestOneReplicaAddsAMember`, `TestAddRenewsTheSet` |
| Redis `TestState` | `TestValues` |
| Redis `TestStalledConnectionDeadline` | The same name, now with a client that ignores deadlines |
| Redis `TestInvestigation`, `TestSharedWindow`, `TestReferences`, `TestLimitedBurst`, `BenchmarkLimitedBurst` | None. History, windows, link references and rate limits are gone. |
| OpenTelemetry `TestSignals`, Prometheus `TestAuxiliaryEvent` | `TestEvents`, `TestStats` |
| Telegram `TestNotificationText`, `TestBoundedText` | `TestFormat`, `TestEverySignalHasAText`, `TestVisitorCannotShapeTheMessage` |
| Telegram `TestEvidencePipeline`, `TestFirstFollowText` | None. Alert evidence and followed links are gone. |
| Telegram `TestSend`, `TestAcknowledgedDelivery` | The same names |
| Zap and Zerolog `TestLog`, `TestStorageFailures`, `BenchmarkObserve` | `TestLog`. Storage failures are in `Stats` instead of events. |
