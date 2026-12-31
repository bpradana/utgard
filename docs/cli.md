# CLI reference

From the Utgard checkout run `go build -o bin/utgard ./cmd/utgard` or `mise run build`. Examples below use the local binary. Alternatively replace the binary with `go run ./cmd/utgard`. Flags follow the command and precede positional arguments.

| Command | Example | Result |
|---|---|---|
| list | `bin/utgard list --preset commerce --json` | Selected names |
| generators | `bin/utgard generators --json` | Sorted field generator names, including the [Faker catalog](scenarios.md#add-realistic-sample-data-with-faker) |
| init | `bin/utgard init library` | New library.json in the working directory. Refuses overwrite |
| validate | `bin/utgard validate examples/custom` | Compile the combined catalog and print selected names |
| graph | `bin/utgard graph --scenario messaging` | Mermaid text per selected scenario |
| routes | `bin/utgard routes --json` | Discovery paths and continuation template |
| preview | `bin/utgard preview --scenario messaging --seed example` | One JSON entry record per selected scenario |
| simulate | `bin/utgard simulate --scenario messaging --steps 1000` | Walk signed links in memory |
| benchmark | `bin/utgard benchmark --steps 10000 --json` | The same walk with bytes, elapsed time and step count |
| schema | `bin/utgard schema` | JSON Schema for scenario editors |
| serve | `bin/utgard serve --dir examples/custom --scenario library` | Local HTTP listener at 127.0.0.1:9080 |
| completion | `bin/utgard completion` | Bash completion definition for the command names |

## Select inputs

Use --dir to add a scenario directory. A positional directory also works for validate. Validation expects a directory, not a single file. Use --scenario for one pack or --preset for a collection. All packs are selected by default. The embedded library defaults to minimal when called from Go. The CLI accepts one --scenario name at a time. For several packs, choose a preset or use WithScenarios in Go. An explicit scenario takes precedence.

For reproducible previews and walks, pass --seed with an arbitrary local label. Never supply a real key as a seed. The serve command rejects seeds. Its ephemeral key changes on each restart.

## Automate checks

```sh
bin/utgard validate --json examples/custom
bin/utgard simulate --dir examples/custom --scenario library --steps 200 --seed ci --json
```

The process exits nonzero on validation or generation errors. Each walk emits one summary per pack. With --json, read one JSON object per line. Steps range from 1 to 1,000,000 per scenario and default to 100. The elapsed value includes local link selection and JSON decoding. Use `mise run bench` for the Go benchmark and a separate load test for application latency.

The CLI has its own defaults. The routes command cannot inspect your running application's options. Inspect engine.Routes() in the host for the actual reserved routes.
