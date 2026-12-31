# Leave capacity for real traffic

When a request gets 429, inspect the event's `BudgetReason` before changing anything.

| Reason | Default per engine | Check first |
|---|---|---|
| `client_rate` | 5 requests/s per ID, burst 10 | Are many clients sharing a proxy ID? |
| `client_concurrency` | 4 concurrent generators per ID | Is a client fetching links in parallel? |
| `rate` | 50 requests/s, burst 100 | Is aggregate traffic sustained? |
| `concurrency` | 32 concurrent generators | Are renderers slow? |

Start with the defaults so that unchanged fields stay valid. This fragment assumes a secret string in a function returning an error.

```go
budget := utgard.DefaultBudget()
budget.MaxConcurrency = 16
engine, err := utgard.New(
	utgard.WithDefaultRoutes(), utgard.WithSecret(secret),
	utgard.WithBudget(budget),
	utgard.WithClientLimit(3, 6),
	utgard.WithClientConcurrency(2),
)
```

The engine checks the client before global admission. Unidentified requests skip client limits. A full client table can also produce `client_rate`. Capacity is 65,536 identities with idle cleanup after five minutes.

Responses default to 8,192 bytes. A large serialized response can produce 503. Inspect your largest record and its links before raising the limit (1,024 to 1,048,576 bytes).

Short links (including entry assignments), honeytoken origins and decisions each have their own local pool. `WithStoreLimits(decisions, origins, links)` sets capacities. Zero selects 65,536 entries per pool. When full, link and token pools evict oldest entries. A missing link returns 404 and a missing token origin prevents recognition. Check `engine.StoreEvictions()` for token and link counts. A full decision pool rejects new keys and reports `state_failed`. Shared stores have their own limits.

Concurrency limits cover generation. Tracking has its own bounded slots. Slow observers, storage and response hooks can still delay requests. Keep server timeouts and upstream controls. [Delays](../guides/active-responses.md) have a separate pool.
