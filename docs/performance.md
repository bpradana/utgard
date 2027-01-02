# Performance

Most requests of your service have nothing to do with decoys. They should cost next to nothing.

## What a normal request costs

Time and heap allocations that Utgard adds to a request for a real route:

| | Time | Allocations |
|---|---|---|
| `net/http` and Chi, no credentials | about 40 ns | 0 |
| `net/http`, with a token or an API key | about 0.2 µs | 1 to 2 (16 to 32 bytes) |
| Gin and Echo, no credentials | about 80 ns | 3 |
| Fiber, no headers | about 0.5 µs, and more with each header | 16 to 19, and more with each header, because the request must be copied |

## What a decoy costs

| | Time | Memory | Allocations |
|---|---|---|---|
| One record with a fake key | about 10 µs | 8 KB | 109 |
| A page of records (`settings`, the default page size) | about 170 µs | 119 KB | 1,370 |

This is the calculation and the JSON only, for a response without network. It happens only when someone visits a decoy.

## What is not in these numbers

- **Detection, alerts and Redis** run after the response, in the background. They use some CPU, but do not hold up a request.
- **Your own code** that runs inside a request: `Identify`, a custom `Source` and traps. Keep them fast.
- **A flood of decoy requests.** Queues are bounded, so events are dropped and counted instead of filling memory. Your rate limits still matter.
- **Memory.** "0 allocations" means for each request. Utgard itself does use memory, see [Memory](production.md#memory).

## Measure it yourself

```sh
git clone https://github.com/bpradana/utgard
cd utgard
GOWORK=off go test -run '^$' -bench 'RealRequest|Decoy' -benchmem .
```

Measured on an Apple M1 Pro with Go 1.27.5: `v1.0.0-rc.3` on 2027-01-02. The adapters were measured for `v1.0.0-rc.2` with temporary benchmarks that are not in the repository. Compare only numbers from the same machine.
