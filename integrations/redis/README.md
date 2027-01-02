# Utgard for Redis

Share tracking and decisions between replicas.

You do **not** need Redis to recognize a decoy key on every replica. The same `Secret` is enough for that. Redis shares what replicas *remember*:

| | Same secret only | With Redis |
|---|---|---|
| Same records, IDs and keys | yes | yes |
| `decoy_key_used` on any replica | yes | yes |
| `exploration`, `burst`, `first_touch` and `key_shared_across_clients` | counted by each replica alone | counted together |
| `Throttle` and `Block` | only on the replica that decided | on all, within about 10 seconds |
| `Release` and `SetEnforcement` | only on the replica you call | on all, within about 10 seconds |
| The 5 requests of `Throttle` | for each replica | still for each replica |

## Install

You need Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/redis@v1.0.0-rc.3
```

Keep the version in the command, because Go does not pick a release candidate by itself.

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

Requests never wait for Redis. When it is slow or down, each replica continues with its own tracking, `Engine.Stats().Degraded` is true, and the engine tries again after 5 seconds. What a replica learned meanwhile is not copied to Redis later, so a block from that time stays on its replica.

## What is stored

- Names are hashes, so Redis holds no client address and no key. Values are decisions, hashes and the origin of a decoy key.
- Sets have at most 16 members, and every entry expires: most after 72 hours or less, those about decoy keys after 60 days, and decisions when they end.
- **The number of entries grows with the number of visitors to decoys.** `Limits.Clients` does not bound it. Use a separate Redis with a memory limit and an eviction policy:

  ```text
  maxmemory 256mb
  maxmemory-policy volatile-lru
  ```

  When it is full, Redis removes the entries that were not used for the longest time. That can include a block, but a replica that remembers the block keeps it.
- **Do not share the instance with something your business needs,** such as sessions or queues. A flood of visitors could push that data out.
- The Redis user needs `EVAL`, `EVALSHA`, `SCARD`, `SADD`, `PEXPIRE`, `SET` and `GET` for the prefix.

[Utgard](../../README.md) · [MIT license](LICENSE)
