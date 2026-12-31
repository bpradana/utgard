# HTTP behavior

These are the middleware defaults before custom response hooks or application-wide decisions.

| Request | Response |
|---|---|
| GET entry or usable continuation | 200 |
| HEAD on the same path | Same status, empty body, consumes capacity and emits an event |
| Other methods including OPTIONS on reserved paths | 405 with `Allow: GET, HEAD` |
| Invalid or expired continuation | 404 |
| Rate or concurrency limit | 429 |
| Rendering or size failure | Usually 503. Recovered panics can yield 500. |
| Unrelated path | Passed to the application. Standalone handler returns 404. |

Default headers include `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`. Ordinary errors have a JSON body such as `{"error":"Not Found"}`. Generation limits apply before method and link checks.

## Response formats

The first comma-separated Accept value is trimmed and matched exactly. An unknown type, wildcard or type with unmatched parameters falls back to JSON. A path ending in `/openapi.json` forces OpenAPI.

| Media type | Body |
|---|---|
| `application/json` | `resource`, `fields` and `links` |
| `text/plain` | Indented JSON |
| `text/html` | Escaped field data and clickable links |
| `application/xml` | Named field and link elements |
| `text/csv` | Key-value rows with spreadsheet formula protection |
| `application/vnd.oai.openapi+json` | OpenAPI 3.0.3 with links represented as GET paths |

XML and CSV use JSON text for non-string values. [Customize output](../guides/customizing-responses.md) or review [temporary responses](../guides/active-responses.md).
