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

Accept negotiation combines repeated fields, ignores media type case and supports parameters, quality weights and wildcards. The most specific range determines each format’s weight. Ties favor request order, then JSON. Missing or unsupported choices and headers over 8 KiB or 32 ranges fall back to JSON. Default responses include `Vary: Accept`. A path ending in `/openapi.json` forces OpenAPI.

| Media type | Body |
|---|---|
| `application/json` | Selected response profile |
| `text/plain` | JSON text |
| `text/html` | Escaped field data and clickable links |
| `application/xml` | Named field and link elements |
| `text/csv` | Key-value rows with spreadsheet formula protection |
| `application/vnd.oai.openapi+json` | OpenAPI 3.0.3 with links represented as GET paths and a record schema for built-in JSON profiles |

The Go library chooses a stable JSON profile using the organization seed. Read `engine.ResponseProfile()` or select one with `WithResponseProfile("classic")`. Classic includes `resource`, `fields` and `links`. Data uses `data` and `links`. Result uses `result` and `navigation`. A custom renderer takes priority.

Review `engine.Warnings()` at startup for the built-in format, default link prefix and reserved email domain. Use `WithWarningHandler` to route warnings to your logger or pass nil to silence them. Use only domains you own.

XML and CSV use JSON text for non-string values. [Customize output](../guides/customizing-responses.md) or review [temporary responses](../guides/active-responses.md).
