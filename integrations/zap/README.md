# Utgard for Zap

Send decoy events to your existing structured Zap logger.

## Install

Use Go 1.26 or later. Run this in your application's module.

```sh
go get github.com/bpradana/utgard/integrations/zap@v0.2.0
```

## Example

Reuse your application's logger.

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/integrations/zap"
	"go.uber.org/zap"
)

func Logging(logger *zap.Logger) utgard.Option {
	return utgard.WithObserver(adapter.New(logger))
}
```

Pass `Logging(logger)` to `utgard.New`. Enable Debug locally, then open a decoy. Look for `event=discovery` and a journey ID. If it is missing, check the core level and sampling configuration.

Discovery, expired links and invalid references use Debug. Deep exploration, admission limits and token use log warnings. Rendering and state failures use Error. Remaining events use Info. The adapter includes client IDs and omits user agents. Review log retention accordingly.

[Combine with other observers](../../docs/observability.md)

[Utgard](../../README.md) · [Documentation](../../docs/README.md) · [MIT license](LICENSE)
