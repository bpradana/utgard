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
