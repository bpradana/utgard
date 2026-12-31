# Utgard for Redis

Share journey links, honeytokens, decisions, alert quotas and investigations between replicas. Choose the roles your service needs.

## Install

Use Go 1.26 or later. Run this in your application's module.

```sh
go get github.com/bpradana/utgard@v0.1.0 github.com/bpradana/utgard/integrations/redis@v0.1.0
```

## Example

Use a host-owned client configured for short request deadlines. For example, start with a dedicated client and adjust these limits to your network and service budget. Enabling context timeouts lets the client apply earlier request deadlines to socket operations. Disable retries to avoid extending outages on the request path. Check dial, pool and socket delays under failure before rollout.

```go
package monitoring

import (
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
	shared "github.com/bpradana/utgard/integrations/redis"
	"github.com/redis/go-redis/v9"
)

func NewClient(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr: addr,
		ContextTimeoutEnabled: true,
		MaxRetries: -1,
		DialTimeout: 50*time.Millisecond,
		ReadTimeout: 75*time.Millisecond,
		WriteTimeout: 75*time.Millisecond,
		PoolTimeout: 25*time.Millisecond,
	})
}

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

Verify by starting a journey on one replica and reading the same identity's summary on another. If it is missing, check identity resolution and `history_failed`. Local fallback does not merge records on recovery. [Plan for outages](../../docs/operations/multiple-replicas.md).

The application owns the Redis client. Close it after the engine and alert worker have stopped using it.

[Utgard](../../README.md) · [Documentation](../../docs/README.md) · [MIT license](LICENSE)
