# Decide which requests belong together

A shared office IP can represent hundreds of people. A laptop can change networks during one visit. Choose the most appropriate identity your host already verifies.

For a signed-in app, use an opaque account or session identifier. For API clients, use an internal key ID. Never pass the credential itself. Observers may log the ID.

This helper reads a verified value from the request context. Install the context value in trusted middleware using the same key type before Utgard runs.

```go
package server

import (
	"context"

	"github.com/bpradana/utgard"
)

type clientKey struct{}

func identity() utgard.Option {
	return utgard.WithClientID(func(ctx context.Context, m utgard.Metadata) string {
		id, _ := ctx.Value(clientKey{}).(string)
		return id
	})
}
```

The resolver replaces `Metadata.ClientID`. In observation mode, an empty result falls back to the peer address. IP identities use an opaque network reference. IPv4 groups by /32 and IPv6 by /64. Change these with `WithIPPrefixes(32, 64)`. Keep IDs within 128 bytes and omit carriage returns and newlines. An invalid ID can leave the request unidentified.

Behind a proxy, the peer may be the proxy itself. Utgard ignores forwarded headers by default. If your proxy appends or rewrites the client's address, pass its exact address or network, for example `WithTrustedProxies("192.0.2.10")`. Utgard walks `X-Forwarded-For` from the right while each hop is trusted. It stops at the first untrusted address.

`WithOnHit` requires `WithClientID` or `WithTrustedProxies`. Without an explicit ID, decisions require a trusted peer and a usable forwarded address. A missing identity never authorizes a decision against a shared proxy.

Unidentified requests still face engine limits. They have no per-client history or active decisions. Test two clients and a shared network before enabling [responses](active-responses.md).
