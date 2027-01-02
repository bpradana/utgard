# Design decisions

Why things are the way they are. "The brief" is the original plan for v1.

## Records and keys

- **Public types as aliases.** `Source`, `Record`, `Field` and `Ref` live in `internal/record`, and the root package
  exports them as type aliases. `builtin` needs these types and the root package needs `builtin`, so defining them
  in the root would be an import cycle. Callers see no difference.
- **Key placement.** A decoy with `Issues` adds `api_key` to single records, not to the list. Hosts often leave
  credentials out of lists, and one repeated value in every row would stand out.
- **Key origin and `Requires`.** A key carries the ID of the decoy that issued it. It unlocks decoys that require
  that ID.
- **Wrong key on a locked decoy.** A genuine decoy key that does not unlock the requested decoy gets 401, and the
  critical event is still sent.
- **Basic authentication.** A decoy key is also recognized as the Basic user name or password, as `curl -u` sends it.
- **Default client reference.** The brief says "peer network". An IPv4 client is its full address, and an IPv6 client
  is its /64. Grouping IPv4 by /24 would mix unrelated clients. Events carry the reference as `Identify` returns it,
  so an operator can act on it.
- **Order of checks.** A wrong method returns 405 before a missing key returns 401.
- **Ownership below a decoy.** Owner decision, 2027-01-02. A decoy owns only child segments shaped like a record ID.
  The brief asks for a decoy 404 on every malformed ID. That would hide a real route such as `/api/admin/login`, so
  those requests go to the host and send no event. An ID-shaped value that does not decode still gets the decoy 404.
- **One key per record.** Owner decision, 2027-01-02. The brief shows one key per decoy and window. Bytes 6-9 of the
  key block now hold the low 32 bits of the record index, and the last 6 bytes must be zero instead of the last 10.
  The brief's vectors are record 0 and do not change. Every client still sees the same key on the same record, and
  `KeyOrigin.Record` tells which record leaked it. Keys from a window more than one ahead are rejected, which makes up
  for most of the shorter check.
- **Key style.** Owner request, 2027-01-02: keys should look like `sk-live-...`. The default prefix is three
  consonants derived from the secret plus `_live_`. It is not a real vendor prefix, because hard rule 6 forbids
  that and secret scanners would report such keys to the vendor. `KeyPrefix` overrides it.
- **The prefix is not checked.** The last 22 characters identify a key. It then survives rotation, a new prefix and a
  visitor who trims it.
- **Builtin text.** Names are invented syllables and hosts end in `.internal`. Counts also depend on the secret.
  Dates are fixed in 2024 to 2026, so replicas agree without a clock; the newest audit event therefore ages.

## Likeness to the host

- **Critical lane.** It is a second queue of the same size as the ordinary one, and it is delivered first.
- **Error pages.** Hosts often answer errors with plain text or a `WWW-Authenticate` header, so
  `Errors` holds an `ErrorResponse` instead of a JSON string. `ListShape.Bare` covers hosts that return an array.
  `Casing` and `IDStyle` are strings, so a saved profile is readable.
- **Integer IDs are not encrypted.** They count up from a start that the secret chooses for each kind, because that is
  what hosts with integer IDs do. A number can therefore be valid for two kinds, and after a rotation an old
  number can name a different record. UUID and prefixed IDs have neither limit.
- **Encoded slashes.** A path with `%2F` goes to the host, because routers disagree about its meaning. Other encoded
  characters are decoded first, as `net/http` does.
- **Trailing slashes.** `/users/` goes to the host unless the decoy is a tree. The host then answers in its own way.
- **What `learn` keeps.** Names, types, media types and a fixed list of harmless header keywords. Text in errors becomes
  the standard status text, so the operator must compare it with the host. Names that are not plain identifiers are
  dropped, because they can be data.

## Detection and decisions

- **Two goroutines after the request.** One worker tracks, calls the store and runs `Decide`. A second one calls the
  observer. A slow observer therefore does not delay a decision, and neither delays a request.
- **Signals are separate events.** Each decoy request sends one event without a signal, or with `decoy_key_used`.
  Every other signal follows as its own event, so counting requests stays simple. Critical events can overtake others.
- **`Event.Operation`.** The brief asks to group addresses that use one key. The value is the decoy, window and
  record of the first key in the group, so replicas agree on it.
- **Thresholds.** Exploration is the third different record. A burst is 10 decoy requests in a fixed 10-second window.
  A client is remembered for 72 hours, which covers the repeat visits after 1, 24 and 48 hours. These are fixed
  until real use shows a need for options.
- **Nonsense probes are visible only on decoys.** They are unknown paths in a tree and IDs that do not decode. Nonsense
  paths elsewhere go to the host unseen, because Utgard must not watch real traffic.
- **Decisions.** `Decide` needs `Identify` and a future `Until`. It runs after a signal, so it affects the next request.
  A client without a reference is never refused. Refusals also cover real routes, decoys and traps.
- **Decisions on other replicas.** A replica looks up a client at most every 10 seconds and in the background. The first
  request there can still pass. This keeps Redis out of the request path.
- **Store failures.** Local tracking always runs beside the store. After an error, a panic or 250 ms, the store is skipped
  for 5 seconds and `Stats().Degraded` is true.
- **Requires with traps.** When there is a trap, a decoy may require the key of any decoy, including its own.
- **`alerts` is small.** Core counts and groups, so `alerts` only maps signals to severity, applies a cooldown and a rate limit,
  and delivers. With several replicas, each one applies its own cooldown. A failed delivery does not start the cooldown.
- **Scripted client.** It calls the handler in the test process with a fake clock and simulated addresses. It opens no
  network connection.

## orgsim and the command

- **One kind per entity.** `orgsim` kinds are entities such as `order`, not scenario resources. An encrypted ID contains
  the kind, so one order under two kinds would have two IDs.
- **Finite counts.** Sizes follow the number of employees, or `Business`. Child collections follow their groups, such as 5
  messages for each conversation. Every reference is reduced to an index that exists. Five kinds appear only in
  references: `commit`, `contract`, `payment`, `repository` and `supplier`.
- **Reference time and clock.** Creation times depend only on `Reference`, default 2026-01-01, so replicas agree. Statuses
  follow the clock, because a build that runs for a year looks fake.
- **Names without storage.** A name follows from the index by a permutation of 802,278 combinations. Names, and therefore
  addresses, repeat only beyond that. A repeated address gets a number.
- **Email domain.** The default is the company name under `.internal`. `example.invalid` gave the decoy away.
- **Larger outcome sample.** `DeepAudit` needs 256 builds before it reports that all have one outcome. With 32, chance
  alone raised it for 3 of 400 seeds.
- **CLI.** `cmd/utgard` has `learn`, and cobra adds `completion` and `--version`. Scenario checks are a Go test with `DeepAudit`, so
  the command does not depend on an experimental module.
- **Local `replace`.** `cmd/utgard` and `experimental/orgsim` point to the core in this checkout, because they are
  developed together. `go install ...@version` refuses a module with `replace`, so the release must remove it. The
  lint rule `gomoddirectives` allows local paths for this.

## Adapters and integrations

- **Adapters are middleware only.** Mounting only the decoy routes would miss a decoy key on a real route, and a path such as `/api/admin/users/login` could not go back to the host.
- **One shared test suite.** `internal/adaptertest` runs each adapter on a real server at 127.0.0.1 and compares every
  header and body with the `net/http` middleware. It is in core, because every adapter module can import it there.
- **Gin.** After a decoy answer without a body, such as `HEAD` on a missing record, Gin wrote its own 404 page. The adapter now
  sends the header itself.
- **Fiber.** The adapter copies the method, path and headers, because Fiber reuses their memory while events still wait. It
  reads the body only when a trap does, so uploads to real routes are not touched. The code exists twice, because the two
  Fiber versions share no types.
- **Redis.** One script adds a member and limits a set to 16 members, so a visitor cannot fill Redis with one set. The store
  returns when its deadline ends, even if the client ignores deadlines, which is the default of go-redis.
- **Redis key prefix.** Requested by the owner: `Config.Prefix`, default `utgard:`.
- **Redis tests use miniredis**, as the owner decided. On 2027-01-02, the store and two replicas also worked with a real Redis 8.4, in a check
  that is not part of the repository.
- **OpenTelemetry has metrics only.** Events are delivered after the request, so a span would have no parent and no
  duration. Creating a meter provider is left to the OpenTelemetry SDK.
- **Log levels.** Critical events are errors, other signals are warnings and ordinary decoy requests are information.
- **Stats.** Prometheus and OpenTelemetry have `RegisterStats`, which reports dropped events and a degraded store.
- **Workspace.** `mise run workspace` adds every module. The other tasks use `GOWORK=off`, so a missing requirement in a
  `go.mod` fails.
- **Overhead of the adapters.** The limit of 0 added allocations for a real request without credentials holds for core and chi.
  Gin and Echo add 3 small allocations and about 80 ns, because they have no `http.Handler` chain. Fiber adds 16 allocations or more
  and about 0.5 to 1 µs, because the request must be copied into an `http.Request`.

## arcade

- **Traps look like the host.** The engine sets the content type and headers of the host profile before a trap answers.
  `TrapContext.Refuse` writes the error page of the profile. Without both, a trap differs from its neighbors.
- **Pieces fall by moves.** A piece falls by one row after every 4 moves, and the answer shows the next 5 pieces. Nothing
  depends on the clock.
- **Every seed is fair.** Each group of 7 pieces has every kind once. A test bot wins 200 of 200 seeds. SHA-256 gives the
  order, so replicas with different Go versions agree.
- **Token.** It holds the whole game in a fixed size and is valid for 2 hours from its own creation, so a slow player can
  go on. The random nonce is part of the token.
- **Endless mode raises the goal.** After 40 lines it asks for 40 more, and its instructions speak of stages.
- **The winner's key** belongs to the configured decoy. An unknown decoy ID hides the whole arcade with a 404, because a trap
  cannot see the configuration of the engine at startup.
- **Repeated wins.** A visitor who sends the winning request again gets the key and `trap_won` again. Detecting that would
  need state on the server. The cooldown in `alerts` groups these events.
- **The rate limit is local to a replica** and remembers 16,384 clients.

## Releases and checks

- **Logo.** A U whose left wall is solid and whose right wall is only slices: half real, half illusion. The word is set in
  Urbanist, which has the SIL Open Font License, and saved as outlines. The files need no font.
- **Binaries belong to `cmd/utgard` tags.** The command is its own module, so its version cannot come from the core tag.
- **`replace` lines stay in development.** `mise run pin VERSION` removes them for a release commit, because the nested modules
  can only require a core version that is already published. The release workflow refuses a module with a `replace` line.
- **Experimental modules** can only be released as v0. The workflow checks this.
- **Two release tests.** `TestSeedRecoveryFindsNothing` tries to recover a seed from 100,000 IDs.
  `TestDeploymentsShareNoText` compares all response texts of 100 secrets.
- **Fuzzing of scenario files.** Go spent nearly the whole minute on making one input smaller, so only 7 inputs ran. CI
  now limits that step.
- **Redis tests on busy machines.** The first CI run failed because one answer from Redis after an outage does not mean that the
  next one arrives in time. The tests now retry with a new key and compare times with those before the outage.

## Since v1.0.0-rc.1

- **Throttle budget.** It belongs to the client, not to the decision, and refills only with time. It therefore also survives a
  change from `Throttle` to `Block` and back.
- **Cycles of locked decoys** are an error. With a trap they are accepted, because a trap can issue any key and the engine does
  not know which ones it does.
- **Learned names.** Nothing in a sample tells a schema name from data. Names with digits are dropped, unusual names are kept
  with a note, and `--strict` drops those too. Notes give numbers, never the names.
- **One key per record stays.** The owner chose this over a key for each visitor, because it is more realistic. Two clients with
  one key can therefore be strangers, so `key_shared_across_clients` is High and not critical. `Operation` still groups them.
- **Controls go through the store.** Services with several pods always use Redis, so `Release` and `SetEnforcement` write there and
  replicas look every 10 seconds, also while they refuse a client. `Store` did not need a new method: a release is a decision
  that enforces nothing and outlives the one it replaces. Each decision has the time it was made, and the last one wins.
- **`no-store` only where it matters.** On every response it would differ from a host that does not send it. A cached refusal is the
  worst case, because it can lock every visitor out of a real route.
- **Docs review.** An outside review of the docs led to pinned versions in every install command, observers in all framework
  examples, a tutorial on one page and less absolute claims. `docs_test.go` checks links, JSON, versions and the tutorial.
- **Only the current version.** Owner decision, 2027-01-02: nobody used the earlier releases, so the docs do not mention them and
  there is no migration guide.
- **Cooldown for each client.** Owner decision, 2027-01-02. Grouping by `Operation` hid the critical alert of a second client with the
  same key, who can be a stranger. `CriticalPerMinute` limits a visitor who changes addresses.
- **Envelope.** Owner decision, 2027-01-02. Constant fields are raw JSON, because a Go map loses their order. They always come before
  the data. The owner preferred this over a template with placeholders, which would allow any order but is harder to check.
- **Fields need a record name.** A list with `code` beside a record without it would look odd, so `New` refuses that.
- **Learned envelopes.** Values are generic, as in errors. `success` and `ok` become `true`, because a successful answer that says `false`
  gives the decoy away. Names that vary per request or page are left out.
- **`go get` and `GOPRIVATE`.** With `GOPRIVATE` or `GONOPROXY` set, Go first asks only its cache. A cached core without a cached adapter
  then ends the search with "does not contain package". Every repository with nested modules can show this. We explain it instead of
  merging the modules, because that would give every host the dependencies of all frameworks.
- **Methods in events** are limited to a known list. Everything else becomes `other`, because its text comes from the visitor.
- **No limit for Redis in Utgard.** Owner decision, 2027-01-02. An allowance of new visitors for each replica was considered. In a flood it would
  weaken detection across replicas, restarts would reset it, and it adds code. A separate Redis with a memory limit solves the same problem.
