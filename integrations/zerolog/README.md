# Utgard for Zerolog

Write decoy events to your Zerolog logger.

## Install

Use Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/zerolog
```

## Example

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/integrations/zerolog"
	"github.com/rs/zerolog"
)

func Observe(cfg *utgard.Config, logger zerolog.Logger) {
	cfg.Observer = adapter.New(logger)
}
```

Every entry has the message `utgard`.

| Level | Events |
|---|---|
| Error | Critical: a decoy key was used or shared |
| Warn | Every other signal |
| Info | Ordinary decoy requests |

The fields are `seen_at`, `signal`, `critical`, `decoy`, `kind`, `method`, `status`, `client`, `operation` and `key_origin`. `client` is the result of `Config.Identify`, by default an IP address, so choose the retention of the log accordingly. A key itself is never logged.

[Utgard](../../README.md) · [MIT license](LICENSE)
