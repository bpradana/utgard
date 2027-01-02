# Utgard for Zap

Write decoy events to your Zap logger.

## Install

You need Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/zap@v1.0.0-rc.1
```

Keep the version in the command, because Go does not pick a release candidate by itself.

## Example

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/integrations/zap"
	"go.uber.org/zap"
)

func Observe(cfg *utgard.Config, logger *zap.Logger) {
	cfg.Observer = adapter.New(logger)
}
```

Every entry has the message `utgard`.

| Level | Events |
|---|---|
| Error | Critical: a decoy key was used |
| Warn | Every other signal |
| Info | Ordinary decoy requests |

With `zap.NewProductionConfig()`, without caller and stack trace, an entry looks like this:

```json
{"level":"error","ts":1798882200.1,"msg":"utgard","seen_at":1798882200,"signal":"decoy_key_used","critical":true,"decoy":2,"kind":"services","method":"GET","status":200,"client":"192.0.2.7","operation":"1.694.7","key_origin":"1.694.7"}
```

| Field | Meaning |
|---|---|
| `signal` | What stood out. Empty for an ordinary decoy request. |
| `critical` | `true` only when a decoy key was used |
| `decoy`, `kind` | The decoy that was asked for. 0 and empty on a real route or a trap. |
| `method` | As the client sent it, so treat it as untrusted text |
| `status` | What Utgard answered. 0 when your app or a trap answered. |
| `client` | The result of `Config.Identify`, by default an IP address. Choose the retention of the log accordingly. |
| `operation` | The same for clients that used the same decoy key. Empty before a client uses one. |
| `key_origin` | Decoy, 30-day window and record that the key came from. Only present with a key. |
| `seen_at` | Time of the request. The log line itself comes a little later. |

A key itself is never logged, and neither is a path, a body or a query. To see what else a client did, search your access log for the same `client` around `seen_at`.

`Config` has one `Observer`. To use this together with other integrations, [combine them](../../docs/alerts.md#several-destinations).

[Utgard](../../README.md) · [MIT license](LICENSE)
