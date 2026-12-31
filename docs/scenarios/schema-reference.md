# Scenario file reference

Use [the JSON Schema](../../schema/scenario.schema.json) in your editor or print it with `utgard schema`. Run `utgard validate DIRECTORY` for checks that depend on the loaded catalog.

| Key | Meaning |
|---|---|
| `apiVersion`, `kind` | `utgard/v1` and `Scenario` |
| `metadata.name` | Unique across built-in and custom scenarios |
| `metadata.description` | Optional description |
| `spec.entry` | Name of a resource in this document |
| `spec.resources` | Map of resource names to definitions |
| `fields` | Map of field names to [generators](generators.md) |
| `relations` | Local links with `resource` and `cardinality` of `one` or `many` |
| `related` | Ordered list of `scenario.resource` destinations |
| `entity` | Shared identity name on a resource or field |
| `groups` | Parent entity names mapped to child counts from 1 to 1,000 |
| `dated` | Status choices that generate a matching timestamp, such as `archived_at` |

For `dated`, declare `created_at` with the timestamp generator and include each named value in the status choices. A group needs a resource entity. Avoid self references, reversed group declarations and conflicting sizes.

Field definitions use `generator`, optional `entity`, `prefix`, `values` and `type`. Enum needs at least one choice. Only invoice generators support `number`. Only literal enum choices support `json`. See [examples](generators.md).

## Limits

- One document per regular `.json`, `.yaml` or `.yml` file, up to 256 KiB. Unknown keys fail decoding.
- Up to 256 scenarios including built-ins, 128 resources each, 64 fields per resource.
- Up to three local relations and 16 cross-scenario destinations per resource. Reserve `next`, `related`, `recent` and `previous_day`.
- Names for scenarios, resources, fields, local relations and entities match `^[a-z][a-z0-9_-]{0,39}$`.
- Prefixes up to 64 bytes. Up to 128 choices of at most 128 bytes each.

`LoadScenario` decodes one document. `New` validates the catalog and relationships. [Test generated records](testing.md) after both succeed.
