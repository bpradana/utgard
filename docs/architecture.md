# Request lifecycle

Suppose a client opens `/api/admin` and then follows `links.next`. The first request starts a journey. On the second request, Utgard reads the encrypted link to decide which record to generate. Both requests pass through the same resource limits.

```mermaid
flowchart TD
  A[Adapter] --> P{Active decision?}
  P -- Yes --> U[Apply host policy]
  P -- No --> B{Reserved path?}
  B -- No --> C[Host application]
  B -- Yes --> D{Rate and concurrency available?}
  D -- No --> E[429]
  D -- Yes --> M{GET or HEAD?}
  M -- No --> N[405]
  M -- Yes --> F{Entry or continuation?}
  F -- Entry --> G[Create journey]
  F -- Continuation --> H[Decrypt and check expiry]
  H -- Invalid --> I[404]
  H -- Valid --> J[Generate one record]
  G --> J
  J --> K[Render and check byte limit]
  K --> L[Return response and emit event]
```

## Construction

`utgard.New` applies options in order and validates key length, paths, resource budgets and TTL. It reads built-in files plus any custom filesystem and checks links before accepting the selected scenario list. Later options for the same setting replace earlier ones. Build one engine per independently budgeted service and reuse it across requests.

## Journeys

Discovery uses a fixed route binding and creates a random journey ID. [Shared entities](organization.md) derive their identities from an organization seed and entity index. Unbound fields use the route, scenario, resource, page and field name. A new visit preserves record fields and refreshes links and optional honeytokens. A repeated continuation within a journey yields stable fields if the definitions and generators match.

A continuation contains encrypted state including the scenario revision, resource, page, depth, reference date, optional navigation preference and expiry. AES-256-GCM authenticates the encrypted state and binds it to the continuation prefix. Links can be replayed until expiry. No session database is required. Depth counts transitions along a link chain. A repeated link retains its depth. Branches can share a journey ID.

Replicas need the same keys, route prefix, scenario definitions, selection order and generators. Expiration is measured from discovery. Following another link does not extend the deadline. Keep clocks synchronized. Changing the selected packs or a scenario definition can invalidate links before their TTL.

## Renderers

The engine inspects the first comma-separated Accept value. It matches registered media types exactly after trimming whitespace. Unknown values fall back to JSON. It does not negotiate quality weights. An openapi.json path selects the synthetic OpenAPI representation.

| Media type | Encoding |
|---|---|
| application/json | Record with fields and links |
| text/html | Static page with escaped fields and nofollow links |
| text/plain | Indented JSON |
| text/csv | Key/value rows for fields and links |
| application/xml | Structured record with named fields and links |
| application/vnd.oai.openapi+json | Synthetic OpenAPI 3.0.3 paths for the generated links |

HEAD follows the same generation path but discards the response body. A renderer error or oversized result returns 503. Panic recovery in the engine returns 500. A custom renderer receives synthetic data and should produce a bounded byte slice without external calls.

## Isolation limits

Without optional response policies, the engine handles only its own routes. Agents that never enter a decoy are invisible to it. The host still owns authentication, request limits, TLS, gateway policy and transport timeouts. Per-engine budgets limit admitted generation, not TCP connections or network bandwidth. Extensions run in the host process. Treat their code and configuration as trusted.
