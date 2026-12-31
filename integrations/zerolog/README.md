# Utgard for Zerolog

Send decoy events to your existing Zerolog logger.

## Install

Use Go 1.26 or later. Run this in your application's module.

```sh
go get github.com/bpradana/utgard/integrations/zerolog@v0.2.0
```

## Example

Reuse your application's logger.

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

Discovery, expired links and invalid references use Debug. Deep exploration, admission limits and token use log warnings. Rendering and state failures use Error. Remaining events use Info. The adapter includes client IDs and omits user agents. Review log retention accordingly.

[Combine with other observers](../../docs/observability.md)

[Utgard](../../README.md) · [Documentation](../../docs/README.md) · [MIT license](LICENSE)
