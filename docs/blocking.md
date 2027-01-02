# Blocking

By default Utgard only watches. You can also let it slow down or refuse a client, on decoys *and* on your real routes.

**Watch first.** Run for some weeks without blocking. You will learn which of your own tools touch decoys.

## Block whoever uses a decoy key

```go
package decoys

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/bpradana/utgard"
)

func EnableBlocking(cfg *utgard.Config) {
	cfg.Identify = func(r *http.Request) string {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			return "" // Unknown clients are never blocked.
		}

		return host
	}

	cfg.Decide = func(_ context.Context, event utgard.Event) utgard.Decision {
		if !event.Critical {
			return utgard.Decision{}
		}

		return utgard.Decision{Action: utgard.Block, Until: time.Now().Add(time.Hour)}
	}
}
```

| Action | What the client gets |
|---|---|
| `Observe` (the default) | Nothing changes |
| `Throttle` | 5 requests at once, then one each second. The rest get 429. |
| `Block` | 403 for everything |

A client that is throttled again keeps what is left of its budget, so more signals never buy it more requests.

Every decision needs an end, `Until`. Utgard ignores a decision without one.

## Get `Identify` right

`Identify` says who is who. A mistake here can lock out innocent people, so `Decide` does not work without it.

- **Behind a proxy or load balancer,** `RemoteAddr` is the proxy. Blocking it blocks *everyone*. Use the address that your own proxy reports, and only from a header that the proxy overwrites. Visitors can write anything into `X-Forwarded-For`.
- **Offices and mobile networks** share one address among many people. Prefer a short block, or `Throttle`.
- **A signed-in account ID** is better than an address, if you can verify it at this point.
- **Return an empty string** if you are not sure. Such a client is never refused.

## Good to know

- `Decide` runs after the request that caused the signal. The *next* request is refused.
- A block also tells the visitor that you noticed. Sometimes it is smarter to watch quietly and close the real hole.
- Without [Redis](../integrations/redis/README.md), a block applies only to the replica that saw the signal. With it, other replicas follow after the client's next request there.
- There is no command to lift a block. Keep it short. A restart clears it when you do not use Redis.
