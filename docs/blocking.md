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

## Undo a block

Sooner or later you block a colleague. `Release` lets one client back in, and `SetEnforcement(ctx, false)` stops all blocking at once:

```go
package decoys

import (
	"net/http"

	"github.com/bpradana/utgard"
)

// AdminRoutes must sit behind your own admin login.
func AdminRoutes(engine *utgard.Engine) http.Handler {
	routes := http.NewServeMux()

	answer := func(w http.ResponseWriter, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway) // Redis did not confirm. Try again.
		}
	}

	routes.HandleFunc("POST /release", func(w http.ResponseWriter, r *http.Request) {
		answer(w, engine.Release(r.Context(), r.FormValue("client")))
	})
	routes.HandleFunc("POST /enforcement/off", func(w http.ResponseWriter, r *http.Request) {
		answer(w, engine.SetEnforcement(r.Context(), false))
	})
	routes.HandleFunc("POST /enforcement/on", func(w http.ResponseWriter, r *http.Request) {
		answer(w, engine.SetEnforcement(r.Context(), true))
	})

	return routes
}
```

Put these routes where a blocked colleague can still reach them, outside the Utgard middleware.

- `client` is exactly what `Identify` returns, such as `192.0.2.7`. You find it in the event.
- **One call is enough for all pods** that share [Redis](../integrations/redis/README.md). The pod that gets the call obeys at once. Each other pod checks Redis when a request arrives, at most every 10 seconds, and obeys from the request after that.
- If Redis does not confirm, you get an error. Only the pod that you called has changed then, so call again.
- A released client is not exempt. If it uses a decoy key again, `Decide` can block it again.
- Each release sends a `client_released` event, so you can see later who was let back in.
- While enforcement is off, Utgard keeps watching and `Decide` keeps running. Blocks that have not expired apply again when you turn it on.

## Get `Identify` right

`Identify` says who is who. A mistake here can lock out innocent people, so `Decide` does not work without it.

- **Behind a proxy or load balancer,** `RemoteAddr` is the proxy. Blocking it blocks *everyone*. Use the address that your own proxy reports, and only from a header that the proxy overwrites. Visitors can write anything into `X-Forwarded-For`.
- **Offices and mobile networks** share one address among many people. Prefer a short block, or `Throttle`.
- **A signed-in account ID** is better than an address, if you can verify it at this point.
- **Return an empty string** if you are not sure. Such a client is never refused.

## Good to know

- `Decide` runs after the request that caused the signal. The *next* request is refused.
- A block also tells the visitor that you noticed. Sometimes it is smarter to watch quietly and close the real hole.
- Refusals carry `Cache-Control: no-store`, so a CDN does not serve them to other visitors.
- Without [Redis](../integrations/redis/README.md), a block applies only to the replica that saw the signal. With it, other replicas follow after the client's next request there.
- Keep blocks short, even though you can undo them.
