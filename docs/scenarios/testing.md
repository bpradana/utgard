# Test a scenario before deployment

From the checkout root, run these checks with the installed CLI.

```sh
utgard validate examples/custom --scenario library
utgard graph --dir examples/custom --scenario library
utgard audit --dir examples/custom --scenario library --strict --seed ci
utgard simulate --dir examples/custom --scenario library --steps 100 --seed ci
```

Validation loads the files. The Mermaid graph shows declared edges. Audit follows rendered links from configured entries and samples eight records per resource. Simulation actually requests records in memory. A successful walk may cover just one branch.

## Check business rules

Run `utgard audit --preset all --deep --strict --seed ci`. The bundled catalog should report `32 scenarios, 92/92 resources reachable, 0 findings`. Deep audit samples 32 records per resource at offsets of 0, 1, 7, 90 and 365 days. It checks historical stability, calendar dates, repeated content and specific business relationships such as invoice totals and build outcomes.

If you see `unreachable`, trace an entry through the graph and check enabled targets. For `foreign_key`, compare the linked ID with the source field and check group sizes. For `response`, check your renderers and byte budget. Keep the seed and date when reproducing a finding.

Use `simulate --catalog` to exercise each pack directly. That bypasses deployment entry selection. For custom Go routes, generators or renderers, call `Audit` or `DeepAudit` on the configured engine too. Sampling cannot establish how effective a decoy is against real visitors.
