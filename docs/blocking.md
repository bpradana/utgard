# Blocking

By default Utgard only watches. You can also let it slow down or refuse a client, on decoys *and* on your real routes.

> **Watch first.** Blocking refuses requests to your *real* routes, so a mistake hurts real users. Run for some weeks without it. You will learn which of your own tools touch decoys.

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
| `Throttle` | 5 requests at once, then one each second. The rest get 429. Each replica counts for itself. |
| `Block` | 403 for everything |

A client that is throttled again keeps what is left of its budget, so more signals never buy it more requests.

Every decision needs an end, `Until`. Utgard ignores a decision without one.

**When does it start?** `Decide` runs in the background, after the request that caused the signal. Once it has answered, the requests that follow from this client are refused on that replica. Requests that arrive in between still pass, usually within milliseconds. [With Redis](#undo-a-block), other replicas follow within about 10 seconds.

## Undo a block

*`Release` and `SetEnforcement` are new and come with the release after `v1.0.0-rc.1`.*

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

**What ends a block?**

| | Without Redis | With Redis |
|---|---|---|
| `Until` is reached | ends | ends |
| `Release` | ends on this replica | ends on all |
| One replica restarts | ends there | comes back with the client's second request |
| `Decide` is removed from the configuration and you deploy | nothing is enforced any more | the same |
| Redis is down | | each replica keeps the decisions it knows |

**If a real user is locked out:** call `Release` for their `client`. Then find out why: did they really use a decoy key, or do they share an address with someone who did? If many people complain at once, call `SetEnforcement(ctx, false)` first and look for the reason after that.

## Get `Identify` right

`Identify` says who is who. A mistake here can lock out innocent people, so `Decide` does not work without it.

| You return | Good | Watch out |
|---|---|---|
| The peer address, `RemoteAddr` | Cannot be faked | Behind a proxy it is the proxy. Blocking it blocks *everyone*. |
| The address your proxy reports | The real client | Only if *your* proxy overwrites the header. Visitors can write anything into `X-Forwarded-For`. |
| An IPv6 address | | One visitor has billions of them. Use the /64 network, as Utgard does by default. |
| A verified account ID | Exact | You must verify the session yourself, because Utgard runs before your sign-in |
| An empty string | Such a client is never refused | It is not tracked either |

Offices and mobile networks share one address among many people. Prefer a short block, or `Throttle`.

Behind your own proxy, accept its header only when the connection really comes from it:

```go
package decoys

import (
	"net/http"
	"net/netip"
)

// BehindProxy reads the client from X-Real-IP, which your proxy must overwrite on every request.
func BehindProxy(proxies ...netip.Prefix) func(*http.Request) string {
	return func(r *http.Request) string {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil {
			return ""
		}

		for _, proxy := range proxies {
			if proxy.Contains(peer.Addr().Unmap()) {
				return network(r.Header.Get("X-Real-IP"))
			}
		}

		return "" // Not from the proxy, so do not guess.
	}
}

// network groups IPv6 addresses by /64, because one visitor has many of them.
func network(text string) string {
	address, err := netip.ParseAddr(text)
	if err != nil {
		return ""
	}

	address = address.Unmap().WithZone("")
	if address.Is4() {
		return address.String()
	}

	prefix, err := address.Prefix(64)
	if err != nil {
		return ""
	}

	return prefix.String()
}
```

## Good to know

- Keep `Decide` fast. It runs outside requests, but a slow one delays detection for everyone.
- A block also tells the visitor that you noticed. Sometimes it is smarter to watch quietly and close the real hole.
- Refusals carry `Cache-Control: no-store`, so a CDN does not serve them to other visitors.
- Without [Redis](../integrations/redis/README.md), a block applies only to the replica that saw the signal. With it, other replicas follow after the client's next request there.
- Keep blocks short, even though you can undo them.
