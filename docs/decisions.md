# v1 decisions

Differences between the v1 brief and the code, and choices made where the brief was open.

## M0

- **Base commit.** The brief calls `7619a9f` the commit tagged `v0.2.0`. The root tag `v0.2.0` is on its
  parent, `581abc1`. Only the nested module tags are on `7619a9f`. `v1` starts from `7619a9f`, as named. That
  commit pins the adapters and integrations to v0.2.0 and updates docs and `.mise.toml`; no core Go file differs.
