# Release check of v1.0.0-rc.3

| | |
|---|---|
| Version | `v1.0.0-rc.3`. The modules in `experimental` are `v0.1.2`. |
| Date | 2027-01-02 |
| Machine | Apple M1 Pro, macOS, arm64 |
| Tools | Go 1.27.5, golangci-lint 2.15.0, govulncheck 1.9.0 |

These results are about this version only. They say nothing about later ones, and an advisory can appear after the scan. Every required check passes. Two limits need a note, below.

| Area | Required | Measured | Result |
|---|---|---|---|
| Real requests without credentials | 0 allocations added, same response | 0 allocations, 40 ns | ✅ core and Chi, see note 1 |
| Real requests with credentials | At most 2 µs added | 0.19 to 0.22 µs, 1 to 2 allocations | ✅ |
| Fault tests | The real handler runs exactly once for every unowned path | Pass with panics, slow observers and a broken store | ✅ |
| Race tests | `go test -race` passes in every module | 15 of 15 modules pass | ✅ |
| Fuzzing | 60 seconds each, no failures | See below | ✅ |
| UUID check | Seed recovery finds 0 matches in 100,000 IDs | 0 matches. The same method finds all 1,000 IDs of a deliberately weak generator. | ✅ |
| Shared strings | 100 secrets share only strings of the profile or field names | No text value is shared by any two secrets | ✅ |
| Replicas | Identical records, IDs and keys with one secret | Pass | ✅ |
| Memory | 1,000,000 clients stay within the configured size | Pass | ✅ |
| Dependencies | Only `golang.org/x/time`, no reachable issue | Only that. `govulncheck` finds no reachable issue in any module. | ✅ see note 2 |
| Coverage | At least 85% in core, every failure rule has a test | 96.7% in the root package, 91% or more in the packages it uses | ✅ |

1. **Adapters.** Measured for `v1.0.0-rc.2`, and the adapters have not changed since. Gin and Echo add 3 small allocations and about 80 ns. Fiber adds about 0.5 µs and 16 to 19 allocations to a request without headers, and more with each header, because the request must be copied. The owner accepted this on 2027-01-02.
2. **Advisories that are not reachable.** Some modules depend on versions with known advisories in code that Utgard does not call: `golang.org/x` packages in the Fiber, Prometheus, Redis and Zerolog modules. OpenTelemetry and `fasthttp` were updated to versions without known advisories. The core has none.

## Fuzzing

Three targets ran at a time, with 2 workers each.

| Target | Runs in 60 seconds |
|---|---|
| Record IDs, `FuzzDecode` | 4,627,166 |
| ID formats, `FuzzFormats` | 3,478,424 |
| Decoy keys, `FuzzDecode` | 5,616,774 |
| Routes, `FuzzMatch` | 6,952,452 |
| Learned profiles, `FuzzProfile` | 244,711 |
| Envelopes, `FuzzEnvelope` | 625,580 |
| Arcade tokens, `FuzzToken` | 1,761,383 |
| Arcade moves, `FuzzMoves` | 38,455 |
| Scenario files, `FuzzLoadScenario` | 7,365 with `-fuzzminimizetime=5x` |

## Tests for the failure rules

| Rule | Test |
|---|---|
| A failure before the path is known runs the host once | `TestPanicBeforeMatchingRunsTheHostOnce` |
| A failure inside a decoy gives the normal 404 | `TestPanicsDoNotReachTheHost`, `TestOwnedFailuresAreNotFound` |
| A failed write never reaches the host | `TestFailedWriteDoesNotReachTheHost` |
| A panic in the host is not swallowed | `TestHostPanicIsNotSwallowed` |
| A slow observer does not delay a request | `TestSlowObserverDoesNotDelayRequests` |
| A broken store falls back to local tracking | `TestBrokenStoreFallsBackToLocalTracking` |
| A failing `Identify` or a missing client is never blocked | `TestPanicInIdentifyDoesNotBlock`, `TestUnidentifiedClientsAreNeverBlocked` |
| A failing trap gives the normal 404 | `TestTrapFailures` |

## The published modules

After a release, `mise run try-published` builds the examples of all 14 READMEs in empty directories.

## Not verified

- The tests use `miniredis`. The store and two replicas were also checked once with a real Redis 8.4, but not with a cluster.
- Nothing here shows how a real attack tool reacts. The scripted client proves designed behavior only.
- Before v1.0, the project still needs an outside security review and at least 30 days of observe-only use on a real service.
