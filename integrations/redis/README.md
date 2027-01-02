# Utgard for Redis

Share tracking and decisions between replicas. A key that leaks on one replica is then recognized on all of them, and a blocked client is blocked everywhere.

## Install

Use Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/redis
```

## Example

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	shared "github.com/bpradana/utgard/integrations/redis"
	"github.com/redis/go-redis/v9"
)

func Share(cfg *utgard.Config, client redis.UniversalClient) {
	cfg.Store = shared.New(shared.Config{
		Client: client,
		Prefix: "shop:decoys:", // Optional. Default "utgard:".
	})
}
```

Every replica needs the same `Secret` and the same `Prefix`. Otherwise it shares nothing, and there is no error. Close the client after the engine.

## When Redis fails

Requests never wait for Redis. When it is slow or down, each replica continues with its own tracking, `Engine.Stats().Degraded` is true, and the engine tries again after 5 seconds. What a replica learned meanwhile is not copied to Redis later.

## What is stored

- Names are hashes, so Redis holds no client address and no key. Values are decisions, hashes and the origin of a decoy key.
- Sets have at most 16 members, and every entry expires: most after 72 hours or less, those about decoy keys after 60 days, and decisions when they end.
- The number of entries grows with the number of visitors. Set a memory limit and an eviction policy such as `volatile-lru`.
- The Redis user needs `EVAL`, `EVALSHA`, `SCARD`, `SADD`, `PEXPIRE`, `SET` and `GET` for the prefix.

[Utgard](../../README.md) · [MIT license](LICENSE)
