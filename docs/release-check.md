# Release check

Results for `v1.0.0-rc.1`, measured on 2027-01-02 on an Apple M1 Pro with Go 1.27.5. Every required check passes. Two limits need a note, below.

| Area | Required | Measured | Result |
|---|---|---|---|
| Real requests without credentials | 0 allocations added, same response | 0 allocations, 40 ns | ✅ core and Chi, see note 1 |
| Real requests with credentials | At most 2 µs added | 0.19 to 0.22 µs, 1 to 2 allocations | ✅ |
| Fault tests | The real handler runs exactly once for every unowned path | Pass with panics, slow observers and a broken store | ✅ |
| Race tests | `go test -race` passes in every module | 15 of 15 modules pass | ✅ |
| Fuzzing | 60 seconds each, no failures | See below | ✅ |
| UUID check | The v0.2.0 seed recovery finds 0 matches in 100,000 IDs | 0 matches. The same method finds all 1,000 old IDs. | ✅ |
| Shared strings | 100 secrets share only strings of the profile or field names | No text value is shared by any two secrets | ✅ |
| Replicas | Identical records, IDs and keys with one secret | Pass | ✅ |
| Memory | 1,000,000 clients stay within the configured size | Pass | ✅ |
| Dependencies | Only `golang.org/x/time`, no reachable issue | Only that. `govulncheck` finds no reachable issue in any module. | ✅ see note 2 |
| Coverage | At least 85% in core, every failure rule has a test | 96.6% in the root package, 91% or more in the packages it uses | ✅ |

1. **Adapters.** Gin and Echo add 3 small allocations and about 80 ns. Fiber adds 32 allocations and about 0.9 µs, because the request must be copied. The owner accepted this on 2027-01-02.
2. **Advisories that are not reachable.** Some modules depend on versions with known advisories in code that Utgard does not call: OpenTelemetry 1.46.0 in `integrations/otel`, `fasthttp` in `adapters/fiberv2`, and `golang.org/x` packages in the Fiber, Prometheus, Redis and Zerolog modules. The core has none.

## Fuzzing

| Target | Runs in 60 seconds |
|---|---|
| Record IDs, `FuzzDecode` | 5,359,154 |
| ID formats, `FuzzFormats` | 4,035,192 |
| Decoy keys, `FuzzDecode` | 6,369,362 |
| Routes, `FuzzMatch` | 6,742,105 |
| Learned profiles, `FuzzProfile` | 765,919 |
| Arcade tokens, `FuzzToken` | 1,777,969 |
| Arcade moves, `FuzzMoves` | 1,398,122 |
| Scenario files, `FuzzLoadScenario` | 26,867 with `-fuzzminimizetime=5x` |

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

## Release rehearsal

In a scratch clone with local tags, all 14 nested modules built against a tagged core after the steps of `mise run pin`, and `go install` of the command reported `v1.0.0-rc.1`.

## Not verified

- The GitHub workflows have never run in their new form. Only their syntax and the shell steps for tags and notes were checked.
- The Redis store was tested with `miniredis`, not with a real Redis server.
- Nothing here shows how a real attack tool reacts. The scripted client proves designed behavior only.
- Before v1.0, the project still needs an outside security review and at least 30 days of observe-only use on a real service.
