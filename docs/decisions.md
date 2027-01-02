# v1 decisions

Differences between the v1 brief and the code, and choices made where the brief was open.

## M0

- **Base commit.** The brief calls `7619a9f` the commit tagged `v0.2.0`. The root tag `v0.2.0` is on its
  parent, `581abc1`. Only the nested module tags are on `7619a9f`. `v1` starts from `7619a9f`, as named. That
  commit pins the adapters and integrations to v0.2.0 and updates docs and `.mise.toml`; no core Go file differs.

## General

- **No backward compatibility.** The owner confirmed this on 2027-01-02. v1 has no shims, aliases for old names,
  deprecated wrappers or decoding of v0.2.0 links. `internal/legacy` is not a compatibility layer: nothing outside
  this module can import it, and M4 deletes it.

## M1

- **Legacy move.** `testkit`, `scenarios`, `schema`, `internal/vary` and the old examples moved with the root
  package, because its tests and embeds use them. `mise run scenarios`, `build` and `run` use the legacy CLI until M4.
- **Modules run with `GOWORK=off`.** The mise tasks run each module on its own, so adapters and integrations use the
  published v0.2.0 core. M5 restores the workspace.
- **CI README examples.** CI compiles adapter and integration examples in a scratch copy pinned to v0.2.0. The root
  README still describes v0.2.0 and is not compiled again until M7 rewrites it.
- **Release workflow.** It still names `./cmd/utgard` and `schema`, so it cannot release this branch. M7 updates it.
- **Public types as aliases.** `Source`, `Record`, `Field` and `Ref` live in `internal/record`, and the root package
  exports them as type aliases. `builtin` needs these types and the root package needs `builtin`, so defining them
  in the root would be an import cycle. Callers see no difference.
- **No placeholder options.** `Config` only has fields that work today. `docs/api-v1.md` holds the full proposal.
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
- **Ownership below a decoy.** A decoy owns every path exactly one segment below it, including malformed IDs, as the
  brief requires. Utgard cannot see the host's routes, so a real child route would be hidden. `Routes()` and the
  `Decoy` comment state this.
- **Synchronous events.** M1 calls the observer after writing a decoy response, and before the host runs on a real
  route. M3 adds the bounded queue and `Close`.
- **Builtin text.** Names are invented syllables and hosts end in `.internal`. Counts also depend on the secret.
  Dates are fixed in 2024 to 2026, so replicas agree without a clock; the newest audit event therefore ages.
