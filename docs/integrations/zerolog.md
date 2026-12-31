# Log visits with Zerolog

Use Go 1.26 or later. In your app, run `go get github.com/bpradana/utgard/integrations/zerolog@v0.2.0`. Reuse your application's logger.

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/integrations/zerolog"
	"github.com/rs/zerolog"
)

func Logging(logger zerolog.Logger) utgard.Option {
	return utgard.WithObserver(adapter.New(logger))
}
```

Pass `Logging(logger)` to `utgard.New`. Enable Debug locally, then open a decoy. Look for `event=discovery` and a journey ID. If it is missing, check the global and logger levels.

Discovery, expired links and invalid references use Debug. Deep exploration, admission limits and token use log warnings. Rendering and state failures use Error. Remaining events use Info. Use `client_ref` in place of the former `client_id` field. The adapter omits host IDs and user agents. Follow `step`, `parent` and `edge` within a journey and check `incomplete` and `history_truncated` before drawing conclusions. Review log retention accordingly.

[Combine with other observers](../observability.md)
