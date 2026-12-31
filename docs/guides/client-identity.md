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

The resolver replaces `Metadata.ClientID`. An empty result falls back to an opaque reference derived from a valid peer IP and the secret. Keep IDs within 128 bytes and omit carriage returns and newlines. An invalid ID can leave the request unidentified.

Behind a proxy, the peer may be the proxy itself. Only use forwarded addresses after checking the immediate peer and your proxy's header handling. Utgard ignores forwarded headers by default.

Unidentified requests still face engine limits. They have no per-client history or active decisions. Test two clients and a shared network before enabling [responses](active-responses.md).
