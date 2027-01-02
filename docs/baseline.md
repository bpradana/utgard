# Baseline

Measured on 2027-01-02 at commit `7619a9f`, before any v1 change. Machine: Apple M1 Pro, 8 cores,
darwin/arm64. Tools: Go 1.27.5, golangci-lint 2.15.0.

## `mise run check --quality`

Exit code 0. Nothing failed, so there are no existing failures to carry forward.

- Format, vet: clean
- Lint: 0 issues
- Race tests: pass in all 12 modules
- Scenarios: 32 scenarios, 92/92 resources reachable, 0 findings

Coverage from the race run:

```text
github.com/bpradana/utgard  79.700s  coverage: 90.3% of statements
github.com/bpradana/utgard/alerts  2.047s  coverage: 89.8% of statements
github.com/bpradana/utgard/cmd/utgard  5.916s  coverage: 73.3% of statements
github.com/bpradana/utgard/examples/nethttp  coverage: 0.0% of statements
github.com/bpradana/utgard/internal/vary  coverage: 0.0% of statements
github.com/bpradana/utgard/testkit  coverage: 0.0% of statements
github.com/bpradana/utgard/adapters/chi  1.788s  coverage: 100.0% of statements
github.com/bpradana/utgard/adapters/echo  1.976s  coverage: 90.0% of statements
github.com/bpradana/utgard/adapters/fiberv2  2.729s  coverage: 94.1% of statements
github.com/bpradana/utgard/adapters/fiberv3  2.776s  coverage: 94.1% of statements
github.com/bpradana/utgard/adapters/gin  2.308s  coverage: 100.0% of statements
github.com/bpradana/utgard/integrations/otel  1.990s  coverage: 57.7% of statements
github.com/bpradana/utgard/integrations/prometheus  1.785s  coverage: 81.0% of statements
github.com/bpradana/utgard/integrations/redis  2.087s  coverage: 80.5% of statements
github.com/bpradana/utgard/integrations/telegram  3.039s  coverage: 88.2% of statements
github.com/bpradana/utgard/integrations/zap  1.951s  coverage: 87.5% of statements
github.com/bpradana/utgard/integrations/zerolog  1.942s  coverage: 71.4% of statements
```

## `mise run bench`

Exit code 0. This task covers the root package only.

```text
cpu: Apple M1 Pro
BenchmarkRateLimitedHistory-8  576291  2072 ns/op  2097 B/op  28 allocs/op
BenchmarkGenerate-8  60722  19041 ns/op  13943 B/op  161 allocs/op
BenchmarkCompany/hr/480-8  128108  9313 ns/op  3731 B/op  75 allocs/op
BenchmarkCompany/messaging/480-8  124041  9722 ns/op  3290 B/op  99 allocs/op
BenchmarkCompany/pipelines/480-8  168747  7079 ns/op  3101 B/op  81 allocs/op
BenchmarkCompany/hr/1000000-8  128046  9368 ns/op  3725 B/op  75 allocs/op
BenchmarkCompany/messaging/1000000-8  121155  9949 ns/op  3300 B/op  99 allocs/op
BenchmarkCompany/pipelines/1000000-8  168224  7208 ns/op  3100 B/op  81 allocs/op
BenchmarkObservation/Pass-8  100000000  11.55 ns/op  0 B/op  0 allocs/op
BenchmarkObservation/Identified/history1-8  30212  40133 ns/op  25613 B/op  288 allocs/op
BenchmarkObservation/Identified/history64-8  29070  41136 ns/op  25626 B/op  287 allocs/op
BenchmarkObservation/Identified/history256-8  28858  41979 ns/op  25645 B/op  287 allocs/op
BenchmarkObservation/Follow-8  25388  47173 ns/op  29244 B/op  315 allocs/op
BenchmarkObservation/Investigate-8  14620  82055 ns/op  156188 B/op  386 allocs/op
BenchmarkObservation/Parallel-8  55688  21199 ns/op  25636 B/op  288 allocs/op
BenchmarkObservation/Alerts-8  24926  48054 ns/op  26175 B/op  301 allocs/op
BenchmarkConcurrentInvestigation-8  16500  73943 ns/op  156298 B/op  388 allocs/op
ok  github.com/bpradana/utgard  22.461s
```
