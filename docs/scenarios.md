# Create a fictional API

A scenario is a JSON or YAML document that describes records and the links between them. You can try the bundled library from the repository root with the [CLI](installation.md).

```sh
utgard validate examples/custom --scenario library
utgard preview --dir examples/custom --scenario library --seed demo
```

Look for a branch with a city and a `holdings` link. Open [library.yaml](../examples/custom/library.yaml) beside the output. Each field describes how to make a value. Each relation gives the visitor somewhere to go.

## Build your own

1. [Write a lending catalog](scenarios/your-first-scenario.md).
2. [Connect records](scenarios/relationships.md) and understand parent links.
3. [Choose generators](scenarios/generators.md) or [add one in Go](scenarios/custom-generators.md).
4. [Validate and test](scenarios/testing.md) before deployment.

Already know what you need? Browse the [built-in catalog](scenarios/built-in-scenarios.md), [file reference](scenarios/schema-reference.md) or [organization settings](organization.md).
