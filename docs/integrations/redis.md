# Share state with Redis

Use Go 1.26 or later. In your app, run `go get github.com/bpradana/utgard/integrations/redis@v0.1.0`. Reuse a host-owned go-redis client.

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
	shared "github.com/bpradana/utgard/integrations/redis"
	"github.com/redis/go-redis/v9"
)

func Shared(client redis.UniversalClient, cfg *alerts.Config) []utgard.Option {
	store := shared.Store{Client: client}
	cfg.Store = store
	return []utgard.Option{
		utgard.WithLinkStore(store),
		utgard.WithDecisionStore(store),
		utgard.WithHoneytokenStore(store),
		utgard.WithInvestigationStore(store),
	}
}
```

Call this before `alerts.New`, append the returned options to your engine options and call `utgard.New(opts...)`. Each line is independent.

| Setting | Shared data |
|---|---|
| `cfg.Store` | Alert counters, cooldowns and destination quotas |
| `WithLinkStore` | Short links and reusable journeys |
| `WithHoneytokenStore` | Token origins |
| `WithDecisionStore` | Temporary decisions |
| `WithInvestigationStore` | Activity lists and rolling windows, including feedback |

The first token issuer wins. Lists are trimmed per client with expiry refreshed on append. Window updates retry transaction conflicts up to four times. Reads don't extend retention. Use separate Redis instances if decisions need independent capacity. Set Redis memory and eviction policies separately. Local global history caps do not bound Redis.

Use a dedicated deployment namespace or isolated database. State keys depend on base path and identity or token. Service and environment scope alert counters, with quotas shared by destination.

Verify by starting a journey on one replica and reading the same identity's summary on another. If it is missing, check identity resolution and `history_failed`. Local fallback does not merge records on recovery. [Plan for outages](../operations/multiple-replicas.md).

The history store combines adjacent rate limits for the same method and budget reason within one UTC second. It reads the last row with `LINDEX` under `WATCH`, merges the count in Go, then uses `LSET` or `RPUSH` in a transaction with trim, expiry and snapshot commands. Allow these list and transaction operations on the history key prefix. The store requires no server-side scripting privileges. Four conflicting attempts trigger the existing local fallback and incomplete measurement indicator.
