# Deploy Utgard in an application

Before the first deployment, [check the routes](#check-route-ownership), [set limits](#configure-limits) and [plan key rotation](#rotate-signing-keys-across-replicas). Test in staging with the same gateway rules you use in production.

Use an engine inside your HTTP service for deployment. The CLI server binds to loopback and starts with a new key every time. It is intended for local previews. See [integration](integration.md) for a runnable host and [security](../SECURITY.md) for trust boundaries.

## Check route ownership

By default, middleware handles GET and HEAD at /api/admin, /api/debug, /api/config, /api/backups, /api/exports, /api/v0 and /api/v0/openapi.json. It also handles **every path starting with /api/v0/resources/** for those methods. Unrelated traffic continues to the application.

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

## Rotate signing keys across replicas

WithSecret signs new links. Both WithSecret and WithPreviousSecret can verify them. Use independent random keys of at least 32 bytes from your secret manager. Never log them. Keep all clocks synchronized and definitions unchanged during a rotation.

For a planned rotation from A to B, use the second verification slot to prepare the old replicas **before** any replica signs with B.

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
3. In staging record the original status of a protected GET, HEAD, unknown route and a harmless POST. Repeat after mounting. Only reserved GET and HEAD paths should change. Check one entry, a returned link and an invalid link through the gateway.
4. Check a related link when multiple packs are enabled. It requires an available link slot after next and declared relations. [The cross-pack exercise](scenarios.md#test-cross-pack-navigation) demonstrates the check.
5. Monitor application latency, 429s, render failures and invalid references during rollout. For rollback remove the middleware and redeploy the previous service configuration. Confirm original route behavior. No visitor database cleanup is required.
