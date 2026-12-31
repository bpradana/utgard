# Deploy Utgard in an application

Before the first deployment, [check the routes](#check-route-ownership), [set limits](#configure-limits) and [plan key rotation](#rotate-encryption-keys-across-replicas). Test in staging with the same gateway rules you use in production.

Use an engine inside your HTTP service for deployment. The CLI server binds to loopback and starts with a new key every time. It is intended for local previews. See [integration](integration.md) for a runnable host and [security](../SECURITY.md) for trust boundaries.

## Check route ownership

By default, middleware handles GET and HEAD at /api/admin, /api/debug, /api/config, /api/backups, /api/exports, /api/v0 and /api/v0/openapi.json. It also handles **every path starting with /api/v0/resources/** for all methods. Unsupported methods return 405. Unrelated traffic continues to the application unless a host policy applies.

Before mounting, compare `engine.Routes()` with your framework's route table and gateway rules. The engine cannot inspect your host router. Check literal paths, parameters and wildcard routes. For example, an existing GET /api/:team handles /api/admin. Enabling the default decoy first would replace that response for the team called admin.

Choose a prefix your gateway forwards and your application does not use. These options reserve /catalog/legacy and /catalog/v0/resources/ under the same origin:

```go
utgard.WithBasePath("/catalog"),
utgard.WithRoutes("legacy"),
```

Changing WithRoutes alone leaves the continuation namespace under the previous base. Keep the external and internal paths aligned. A proxy that strips a prefix can allow the first request but break all generated links.

## Configure limits

Construct the engine once per service instance. Each engine has its own budget. Two replicas with default settings can admit a combined sustained rate of 100 requests per second when traffic is evenly distributed.

| Setting | Default | Accepted values and effects |
|---|---|---|
| WithJourneyTTL | 24 hours | At least one second. Expiry is measured from discovery |
| Budget.RequestsPerSecond | 50 | Positive whole number of admissions per second |
| Budget.Burst | 100 | Positive number of requests available in a full token bucket |
| Budget.MaxConcurrency | 32 | 1–65,536 simultaneous generators |
| Budget.MaxResponseBytes | 8192 | 1024–1,048,576 bytes per rendered body |

WithBudget replaces the entire structure. Start with `limits := utgard.DefaultBudget()`, set individual fields and pass `utgard.WithBudget(limits)`. Capacity exhaustion returns 429 with Retry-After of one second. Oversized output returns 503 after serialization. Bound connection counts, timeouts and request sizes at ingress too. Custom callbacks must be bounded and concurrency safe.

## Rotate encryption keys across replicas

WithSecret encrypts new links. Both WithSecret and WithPreviousSecret can verify them. Use independent random keys of at least 32 bytes from your secret manager. Never log them. Keep all clocks synchronized and definitions unchanged during a rotation.

For a planned rotation from A to B, use the second verification slot to prepare the old replicas **before** any replica encrypts with B.

| Phase | WithSecret | WithPreviousSecret | Gate before proceeding |
|---|---|---|---|
| Initial | A | unset | Ensure no older key is still required |
| Prepare | A | B | All replicas can verify B and still issue A |
| Switch | B | A | Finish replacing A signers. Record when the last one stopped |
| Retire | B | unset | Wait the longest TTL issued under A after the last A signer stopped, plus clock-skew margin |

During the switch, request a fresh entry directly from each replica version in staging. Send its next link to the other version. Check both directions for 200, then follow another link back. A single successful request through a load balancer does not exercise both versions.

If you roll back during the switch, keep both keys accepted on all replicas until links from the abandoned signer expire. If a key is compromised, remove it from both slots immediately and expect outstanding links to fail.

## Roll out scenarios and monitor

1. Validate the mounted directory and enabled names before deployment. The [scenario guide](scenarios.md) covers built-ins, Faker and Go extensions. New scenario revisions can invalidate existing links. Deploy the same revision and selection order across replicas.
2. Use [observability](observability.md) to connect a registry and sampled logs. Exclude raw paths, query strings and bodies from ingress logs and traces. Disable response caching for decoys.
3. In staging record the original status of a protected GET, HEAD, unknown route and a harmless POST. Repeat after mounting. Check that all methods on reserved paths use the intended policy. Check one entry, a returned link and an invalid link through the gateway.
4. Check a related link when multiple packs are enabled. It requires an available link slot after next and declared relations. [The cross-pack exercise](scenarios.md#test-cross-pack-navigation) demonstrates the check.
5. Monitor application latency, 429s, render failures and invalid references during rollout. For rollback remove the middleware and redeploy the previous service configuration. Confirm original route behavior. No visitor database cleanup is required.

## Client identity and response policy

Mount middleware around the whole application for token recognition and temporary decisions. Registering individual routes covers only those routes. The default HTTP identity is a keyed pseudonym of the socket peer. Forwarded headers are ignored. Behind a proxy, resolve identity in trusted host middleware, validate the immediate peer and proxy chain, then supply an opaque session or account identifier through the context. Never use a raw API key, cookie or unverified header as an identifier.

The following options assume the host provides `accountID` and `isInternal` functions. Only enable automatic decisions after evaluating false positives for shared identities.

```go
utgard.WithClientID(func(ctx context.Context, _ utgard.Metadata) string {
    return accountID(ctx)
}),
utgard.WithAllowlist(isInternal),
utgard.WithHoneytokens("configuration"),
utgard.WithOnHit(func(ctx context.Context, event utgard.Event) utgard.Decision {
    if event.Kind == "honeytoken_used" {
        return utgard.Decision{Action: utgard.Reauthenticate, TTL: 15 * time.Minute}
    }
    return utgard.Decision{}
}),
```

A successful discovery can affect subsequent requests. Token use can affect the presenting request. The callback runs synchronously, independently of alert cooldowns. Keep it fast and idempotent. The host owns revocation and login flows. Throttle, Reauthenticate and Block return 429, 401 and 403 respectively. Delay holds confirmed clients for 2–4 seconds, skips waits above eight concurrent delays by default and respects cancellation. Use WithDelayLimit to change this cap. Decisions default to 15 minutes. Allowlisted clients still generate observations.

WithClientLimit defaults to five admissions per second and burst ten per identified client before the global budget. Up to 65,536 buckets are retained per engine with five-minute idle eviction. Callers of Handle without identity use the global budget alone. Use HandleWithMetadata to supply ClientID and a request-scoped Header accessor. Do not retain the accessor.

WithHoneytokens adds a synthetic api_key to selected scenario entries. Only use these values as decoys. The host must never provision them as credentials. WithCredentialHeaders replaces the default Authorization and X-API-Key checks. Keep credential and response data out of logs. Token digests expire seven days after journey expiry. Storage failures omit new tokens or skip unavailable decisions. Host authentication must always remain in force.

The in-memory state store holds up to 65,536 entries and resets at restart. For shared state pass `utgard.WithStateStore(redis.Store{Client: client})` from the Redis integration. Use a dedicated Redis namespace or database per deployment. Limiters remain local. Rotate encryption keys before issuing 2^32 links per key across all replicas, counting every relation and pagination link.

## Match the host API

Use WithContinuationPath("records") to serve links under /api/records/. WithRouteScenarios maps relative entry names to catalog packs. Default presets bind config, backups, exports and debug to configuration, backups, exports and observability. Explicit WithScenarios selections restrict these defaults. Other entries start at the first selected pack. Explicit route bindings can add a catalog pack outside the navigation list.

WithRenderer receives the internal Record including Scenario and Page. Encode the fields, envelope and pagination links your API uses. WithHeaders replaces default headers. WithResponseHook receives the request and response for final adjustments, including error bodies and OPTIONS behavior. Preserve cache protection and enforce suitable HTML security headers at the host. WithEmailDomain accepts an operator-owned domain. Ownership cannot be verified offline. The default remains example.invalid.
