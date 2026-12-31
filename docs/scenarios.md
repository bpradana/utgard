# Build a scenario from scratch

A scenario describes **what a visitor can discover and where each link goes**. Utgard creates the records when a client requests them. You supply a small graph of resource types, the fields each type exposes, and the links between them.

This guide builds a fictional museum catalog. By the end you can follow a collection to an object, read its inspection history, return to the same object, and check that a separate venue directory always opens at page zero.

| I want to… | Start here |
|---|---|
| Try an existing two-resource pack | [Run the library example](#run-the-library-example) |
| Write my first scenario | [Choose the journey](#1-choose-the-journey) |
| Decide between one and many | [Predict the page numbers](#4-predict-the-page-numbers) |
| Check every branch locally | [Follow real links](#5-follow-real-links) |
| Add names, companies and other sample data | [Faker generators](#add-realistic-sample-data-with-faker) |
| Generate a domain-specific value | [Extend the generators in Go](#extend-the-generators-in-go) |
| Diagnose a failed build or rollout | [Debug a scenario](#debug-a-scenario) |

## Run the library example

From the Utgard repository root, build the CLI. The shell exercises use Go, curl and jq. If you use mise, `mise run build` also produces the same binary.

```sh
go build -o bin/utgard ./cmd/utgard
bin/utgard validate --scenario library examples/custom
bin/utgard preview --dir examples/custom --scenario library --seed demo
```

Open [library.yaml](../examples/custom/library.yaml) beside the output. The response contains `resource: branches` because the entry is `branches`. The link called `holdings` goes to `books`. The name of the link tells the reader what to do. Its target tells the engine which resource to render.

## 1. Choose the journey

Write one sentence describing what the client can do. For this example, a curator opens a collection, browses an object, checks an inspection, and returns to the object. A second branch leads to a common directory of venues.

Sketch the graph before writing fields. Each arrow below becomes a named relation. A return link must be declared explicitly.

```mermaid
flowchart LR
    C[collections] -->|browse| O[objects]
    O -->|collection| C
    O -->|history| I[inspections]
    I -->|item| O
    C -->|directory| V[venues]
    V -->|catalog| C
```

Three decisions determine the shape of this scenario.

1. **Entry.** Collections are useful immediately because they give two choices. An inspection would start the user in the middle of the journey.
2. **Identity.** The same object should have the same accession code when revisited. Keep links to and from inspections on the same page.
3. **Shared destinations.** Every collection should be able to open the same directory within a journey. Reset the page when following directory.

A field is appropriate for a short value such as an accession code. Use a relation for something with its own fields or navigation. An enum is appropriate for a small set of labels. It cannot enforce a workflow across requests.

## 2. Start with one resource

Create a scratch directory outside the repository. Keep this terminal open so the variable remains available.

```sh
packs=$(mktemp -d)
printf 'Scenario directory: %s\n' "$packs"
```

Save the following as `museum.yaml` inside that directory.

```yaml
apiVersion: utgard/v1
kind: Scenario
metadata:
  name: museum
spec:
  entry: collections
  resources:
    collections:
      fields:
        code: {generator: reference, prefix: "COL-"}
        theme: {generator: enum, values: [textiles, ceramics, prints]}
```

```sh
bin/utgard validate --scenario museum "$packs"
bin/utgard preview --dir "$packs" --scenario museum --seed lesson |
  jq '{scenario, resource, page, fields, links: (.links | keys)}'
```

Validation should print `[museum]`. The first record has a code and theme, starts on page zero, and exposes only `next`. Utgard adds pagination even when a resource has no declared relations.

The filename is for people. The CLI selects the pack by `metadata.name`. The `spec.entry` value must match a key inside `spec.resources`. A resource called collections does not create an HTTP endpoint called /collections. The application chooses the discovery routes independently.

**Starting from JSON?** Run `(cd "$packs" && "$OLDPWD/bin/utgard" init gallery)` from the repository root. This creates gallery.json with warehouse resources and a new scenario name. Rename the resources, entry and relation targets together. Keep only one definition of each scenario name across all files.

## 3. Add the other resources

Replace the contents of the same museum.yaml file with the complete definition. Do not append a second YAML document. The inline and indented mapping styles are interchangeable.

```yaml
apiVersion: utgard/v1
kind: Scenario
metadata:
  name: museum
  description: Fictional collection catalog
spec:
  entry: collections
  resources:
    collections:
      fields:
        code: {generator: reference, prefix: "COL-"}
        theme: {generator: enum, values: [textiles, ceramics, prints]}
      relations:
        browse: {resource: objects, cardinality: many}
        directory: {resource: venues, cardinality: one}

    objects:
      fields:
        accession: {generator: reference, prefix: "OBJ-"}
        condition: {generator: enum, values: [stable, fragile, unknown]}
      relations:
        collection: {resource: collections, cardinality: many}
        history: {resource: inspections, cardinality: many}

    inspections:
      fields:
        id: {generator: uuid}
        recorded_at: {generator: timestamp}
      relations:
        item: {resource: objects, cardinality: many}

    venues:
      fields:
        location: {generator: city}
      relations:
        catalog: {resource: collections, cardinality: one}
```

Read the `objects.history` relation as “when the client follows history from an object, render inspections at the same page.” The target is a resource name in this pack. Links to other selected packs are handled separately.

```sh
bin/utgard graph --dir "$packs" --scenario museum
bin/utgard preview --dir "$packs" --scenario museum --seed lesson |
  jq '{scenario, resource, page, fields, links: (.links | keys)}'
```

The graph should have all six declared arrows, including the return paths. The seeded preview on this version produces the following projection. The jq filter replaces signed URLs with link names to make the output easy to compare.

```json
{
  "scenario": "museum",
  "resource": "collections",
  "page": 0,
  "fields": {
    "code": "COL-c3a4b237d30d",
    "theme": "ceramics"
  },
  "links": ["browse", "directory", "next"]
}
```

The existing fields keep their values. Adding a relation changes the definition revision and can change all signed URLs. Compare generated values and link names in tests instead of copying the URLs into fixtures.

## 4. Predict the page numbers

Each response represents **one record at one page number**. In this version, cardinality controls the destination page. Both options produce a single link.

| Start | Action | Destination | Why |
|---|---|---|---|
| collections 0 | next | collections 1 | Pagination increments the current page |
| collections 1 | browse | objects 1 | many preserves the page |
| objects 1 | history | inspections 1 | many preserves the page |
| inspections 1 | item | objects 1 | many returns to the same numbered object |
| collections 1 | directory | venues 0 | one resets to zero |
| venues 0 | catalog | collections 0 | one returns to the entry page |

**Try changing one line.** Set inspections.item to `cardinality: one`. The return path from inspections 1 now goes to objects 0. If you start at collections 0, you cannot see this mistake. Always test a nonzero page. Restore `cardinality: many` before running the checks in step 5.

There is no stored parent pointer. If a visitor follows next on inspections 1 before returning, the page becomes 2. Following item with many then opens objects 2. If the design requires several inspections permanently belonging to a specific object, the current schema cannot model that relationship. Use a single inspection summary or model the archive as an independent collection.

## 5. Follow real links

Start the local listener in the terminal where you defined packs.

```sh
bin/utgard serve --dir "$packs" --scenario museum
```

In another terminal run the following block. It uses one entry response for both branches. A second call to /api/admin would start a different journey.

```sh
(
set -eu
origin=http://127.0.0.1:9080
follow() {
  link=$(printf '%s\n' "$1" | jq -er --arg key "$2" '.links[$key] | strings') || return 1
  case "$link" in
    /api/v0/resources/?*) curl -fsS "$origin$link" ;;
    *) echo "Missing or invalid link: $2" >&2; return 1 ;;
  esac
}
first=$(curl -fsS "$origin/api/admin")
second=$(follow "$first" next)
item=$(follow "$second" browse)
report=$(follow "$item" history)
again=$(follow "$report" item)
venue=$(follow "$second" directory)
parent=$(follow "$item" collection)
catalog=$(follow "$venue" catalog)

printf '%s\n' "$first" "$second" "$item" "$report" "$again" "$venue" "$parent" "$catalog" |
  jq -se '
    length == 8 and
    all(.[]; .scenario == "museum" and (.fields | type == "object" and length > 0)) and
    (map([.resource, .page]) == [
      ["collections",0], ["collections",1], ["objects",1], ["inspections",1],
      ["objects",1], ["venues",0], ["collections",1], ["collections",0]
    ]) and
    (.[2].fields == .[4].fields) and
    (.[1].fields == .[6].fields) and
    (.[0].fields == .[7].fields)'
)
```

Expect `true` and a zero exit status. The check verifies all six named relationships, page numbers and revisited fields. The signed URLs can differ because the navigation depth changes. If it fails, print one response inside the block with `printf '%s\n' "$report" | jq .` to inspect the destination.

Stop the server with Ctrl-C. Restart after editing the file. The local server generates a new signing key each time, so obtain a new entry response before repeating the test.

## 6. Exercise the scenario in CI

```sh
bin/utgard validate --scenario museum "$packs"
bin/utgard simulate --dir "$packs" --scenario museum --steps 100 --seed lesson --json
```

A successful simulation prints a summary containing scenario, steps, bytes and elapsed time. A failure returns a nonzero exit code. Use a stable seed for repeatable data and avoid assertions on elapsed time.

The simulator alternates next with the first other link in sorted name order when available. In this example, browse sorts before directory and collection sorts before history. Even a long simulation can miss the venue and inspection branches. Keep the explicit checks above for the paths that matter.

## Choose fields that stay consistent

A field's seed depends on the journey ID, scenario, resource, page and field name. Within the same journey, revisiting the same page produces the same input for a deterministic generator. Renaming a field changes its seed. Two fields called id on different resource types get different seeds.

| Generator | YAML field definition | Result |
|---|---|---|
| uuid | `id: {generator: uuid}` | UUID-shaped string |
| reference | `code: {generator: reference, prefix: "OBJ-"}` | OBJ- followed by 12 hexadecimal characters |
| company | `owner: {generator: company}` | Fictional organization label |
| city | `location: {generator: city}` | Fictional place name |
| timestamp | `recorded_at: {generator: timestamp}` | UTC time in 2024, independent of the current date |
| enum | `condition: {generator: enum, values: [stable, fragile]}` | One of the supplied strings |

All field values render as strings. Quote values like `"001"` to preserve their spelling. The enum generator ignores prefix. Include any required prefix in each choice. Repeated choices can produce repeated values. No generator guarantees a unique database key.

**Keep claims consistent with what the engine can generate.** Two independently seeded dates can appear in either order. Prefer one recorded_at field over a pair of started_at and completed_at timestamps. A random status and a random explanation can contradict each other. Use one enum with complete phrases when the two must agree. To refer to a collection from an object, use a collection link. A generated collection_id field would have no knowledge of the collection's id.

## Add realistic sample data with Faker

Utgard includes a curated set of [gofakeit](https://github.com/brianvoe/gofakeit) generators. Use the same field syntax as uuid or enum. No additional Go registration is needed.

```sh
bin/utgard generators --json
bin/utgard preview --scenario hr --seed demo | jq '.fields'
```

For a complete exercise, save the following as directory.yaml in a dedicated scenario directory. Use a new pack name such as staff_directory because hr already exists in the built-in catalog.

```yaml
apiVersion: utgard/v1
kind: Scenario
metadata:
  name: staff_directory
spec:
  entry: employees
  resources:
    employees:
      fields:
        display_name: {generator: faker.name}
        contact: {generator: faker.email}
        role: {generator: faker.job_title}
        badge: {generator: reference, prefix: "STAFF-"}
      relations:
        employer: {resource: companies, cardinality: one}
    companies:
      fields:
        name: {generator: faker.company}
        office: {generator: faker.city}
```

Run the following commands from the repository root, substituting the actual directory path.

```sh
bin/utgard validate --scenario staff_directory ./custom
bin/utgard preview --dir ./custom --scenario staff_directory --seed demo
bin/utgard simulate --dir ./custom --scenario staff_directory --steps 100 --seed demo
```

Changing pages generates a new employee. Within one journey, every employer link resolves to companies page zero, so those employees share a stable organization. To see a different company on each page, change employer to many.

| Use case | Generator names |
|---|---|
| People | `faker.name`, `faker.first_name`, `faker.last_name`, `faker.username`, `faker.email` |
| Work | `faker.company`, `faker.job_title` |
| Regional data | `faker.city`, `faker.country`, `faker.language`, `faker.time_zone`, `faker.currency` |
| Products | `faker.product_name`, `faker.product_category`, `faker.material`, `faker.color` |
| Catalogs | `faker.book_title`, `faker.book_genre` |
| Software and files | `faker.app_name`, `faker.app_version`, `faker.file_extension`, `faker.mime_type` |
| Text | `faker.word`, `faker.sentence` (eight words of placeholder text) |

The dot belongs in the generator value. Field keys still follow the ordinary naming rules. The existing company and city generators retain their original small catalogs. Choose faker.company and faker.city when you want more variety.

**Consistency.** Each field has its own deterministic random source. A name, first name and last name generated separately may describe different people. Choose one display_name when the parts must agree. The same principle applies to location pairs, book titles and genres, or file extensions and MIME types. Pin the same Utgard and gofakeit versions across replicas because library updates can change generated values.

**Privacy.** Names, places and titles can coincide with real ones. Never treat sample records as verified identities. The email generator constructs a synthetic local part under example.invalid and does not use real mail providers. Keep prefixes free of real identifiers. Utgard accepts only registered generator names and does not evaluate arbitrary Faker templates from scenario files.

## Extend the generators in Go

Suppose an object needs a shelf code shaped like B-042. A prefix on reference cannot give a three-digit decimal suffix. Register a generator in the embedding application.

First, copy the museum file to a separate directory. Add this field under `spec.resources.objects.fields` in the copy.

```yaml
shelf: {generator: shelf_code}
```

The following function belongs in your Go application. It accepts the path to the directory containing the modified museum file. Use the same generator implementation on every replica.

```go
package catalog

import (
    "fmt"
    "os"

    "github.com/bpradana/utgard"
)

func NewCatalog(secret, dir string) (*utgard.Engine, error) {
    return utgard.New(
        utgard.WithSecret(secret),
        utgard.WithScenarioFS(os.DirFS(dir)),
        utgard.WithScenarios("museum"),
        utgard.WithGenerator("shelf_code", func(seed uint64) string {
            aisle := 'A' + rune((seed / 1000) % 6)
            return fmt.Sprintf("%c-%03d", aisle, seed%1000)
        }),
    )
}
```

The aisle is A through F and the number is 000 through 999. For example, seed 1042 maps to B-042. The callback receives one number. It cannot inspect sibling fields or the preceding resource. Keep it deterministic, bounded and safe for concurrent requests. Avoid clocks, global counters, network calls and reads from production data.

The stock CLI cannot discover functions in your application. Expect it to reject shelf_code. Test the modified pack by constructing NewCatalog in a Go test, requesting the entry, following browse and checking the shelf field against `^[A-F]-[0-9]{3}$`. Revisit the same link to verify stability. Continue using the stock CLI for the original museum pack.

## Combine packs and control discovery

Loading a directory, selecting scenarios and exposing endpoints are independent decisions.

| Go option | What it controls |
|---|---|
| WithScenarioFS(os.DirFS(dir)) | Adds definitions to the catalog. All supported files are validated at startup |
| WithScenarios("museum", "documents") | Enables these two packs in this order. Either may be selected at discovery |
| WithBasePath("/api") | Sets the common HTTP prefix |
| WithRoutes("catalog", "legacy") | Replaces the default discovery routes with /api/catalog and /api/legacy |

The route name does not select the pack. To guarantee that a particular entry opens museum, use an engine with museum as its sole enabled pack. Separate engines need distinct continuation namespaces, which you can provide with distinct base paths.

A declared relation can only point to another resource in the **same** scenario. With multiple scenarios enabled, Utgard can add a `related` link. This goes to the next scenario's entry at the current page, wrapping around at the end of the list. It appears only if space remains after next and the declared relations. With three declared relations, all four link slots are occupied. Leave room if you want cross-pack navigation.

The CLI preview and simulation construct a separate engine for each selected scenario. To check cross-pack links, use serve with multiple packs or test the embedding application.

| Preset | Enabled packs in order |
|---|---|
| minimal | organizations |
| enterprise | organizations, hr, crm, documents, messaging |
| commerce | marketplace, inventory, fulfillment, billing |
| platform | infrastructure, projects, pipelines, registry, deployments, observability |
| all | Every loaded pack, sorted by name |

The core defaults to minimal. The CLI defaults to all. A nonempty explicit scenario list takes precedence. Use `bin/utgard list --dir "$packs" --json` to inspect the combined catalog.

## Test cross-pack navigation

The CLI accepts one scenario name or a preset. It cannot select two arbitrary names. In Go, use `utgard.WithScenarios("museum", "documents")` together with the filesystem containing museum.yaml. With these two packs, related goes to the other pack when a slot is free.

To verify the behavior using only the CLI, stop any existing preview. Start the commerce preset, which has four packs and no custom files.

```sh
bin/utgard serve --preset commerce
```

In a second terminal, follow the signed link and check the destination against the preset order. The starting pack is chosen at discovery, so the assertion handles all four possibilities.

```sh
(
set -eu
origin=http://127.0.0.1:9080
start=$(curl -fsS "$origin/api/admin")
link=$(printf '%s\n' "$start" | jq -er '.links.related | strings')
case "$link" in
  /api/v0/resources/?*) target=$(curl -fsS "$origin$link") ;;
  *) exit 1 ;;
esac
printf '%s\n' "$start" "$target" |
  jq -se '
    {marketplace:"inventory", inventory:"fulfillment", fulfillment:"billing", billing:"marketplace"} as $next |
    length == 2 and ($next[.[0].scenario] != null) and
    .[1].scenario == $next[.[0].scenario] and .[1].page == 0'
)
```

Expect `true`. Stop this preview with Ctrl-C before running another listener.

## Authoring reference

Associate [the JSON Schema](../schema/scenario.schema.json) with your files through your editor settings. Keep editor-only keys out of the scenario. The decoder rejects unknown fields. The schema checks structure, while the runtime checks limits, references and generator availability.

| Setting | Constraint |
|---|---|
| apiVersion, kind | Exactly utgard/v1 and Scenario |
| metadata.name | Unique across embedded and external packs. A filename does not override a built-in name |
| Identifiers | Scenario, resource, field and link names match `^[a-z][a-z0-9_-]{0,39}$` |
| spec.entry | Existing resource in this pack |
| fields | Up to 64 per resource |
| prefix | Up to 64 bytes. Used by non-enum generators |
| values | Enum requires 1–128 choices, each up to 128 bytes |
| relations | Up to three per resource. The names next and related are reserved |
| cardinality | Exactly one or many |
| Files | One document per regular .json, .yaml or .yml file. Up to 256 KiB per file |
| Catalog | Up to 128 resources per pack and 256 packs including built-ins |

Resource cycles are legal. The engine renders one resource per request. A disconnected resource can pass validation but remain unreachable. Check that you can trace a route from the entry to each node. A directory walk includes nested folders, so keep drafts and editor schemas outside the loaded directory.

## Debug a scenario

To see a real failure, change `resource: inspections` to `resource: inspection` under objects.history. Run validate again. Expect `museum.yaml: invalid relation objects.history`. The error points to the **source** of the bad link. Restore the plural target before continuing.

| Symptom | Check | Correction |
|---|---|---|
| unknown entry | Does spec.entry match a resource key exactly? | Update the entry when renaming a resource |
| duplicate scenario | Did you copy a file without changing metadata.name? | Give it a unique name or move the old file outside the loaded tree |
| invalid field | Check the generator name, enum choices, prefix length and field identifier | Correct the declaration or register the generator before construction |
| invalid relation | Check target, cardinality, name and reserved keys | Use a local resource key and one or many |
| Validation passes but the new pack never appears | Check the explicit scenario list and preset | Select the pack directly for a focused test |
| A return link opens the wrong record | Compare the page before and after the link | Use many to preserve a page, or one to reset it |
| A signed link returns 404 after an edit | Check scenario revision, expiry and signing keys | Obtain a fresh entry from the running instance |
| A valid definition returns 503 | Review rendered size, link count and renderer errors | Reduce fields or values and test the largest representation before raising the budget |

## Review before deployment

- Validate the exact directory that the service will mount. Use a dedicated read-only directory containing fictional data only.
- Exercise every named link, including return paths from pages above zero. Test related links with all intended packs enabled.
- Check the actual HTTP representations consumers can request. A small JSON response may grow when encoded as HTML or XML.
- Keep keys, generator code, selection order and definitions aligned across replicas. A definition change can invalidate links created by an earlier revision.
- Roll out the directory and service configuration together. Restart to load changes. Keep the previous pack bundle for rollback.
- Watch invalid_reference and render_failed events during the rollout. See [observability](observability.md), [production settings](production.md) and [troubleshooting](troubleshooting.md).
