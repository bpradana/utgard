# Recognize a copied credential

A honeytoken is a fictional credential with no permissions. If someone submits it to another endpoint, you can connect that request to the journey that issued it.

Add `utgard.WithHoneytokens("configuration")` to an engine with the default routes and scenario selection. Wrap the whole application in middleware. Register an [observer](../observability.md).

1. In a local test, GET `/api/config`. Its entry record now contains `api_key` inside the selected response envelope.
2. Submit that value to your local health handler in `X-API-Key`. Avoid recording the value in logs or shell history.
3. Look for `honeytoken_used`. Without a response policy the real handler still runs. Keep ordinary authentication in place.

Utgard checks `Authorization`, `X-API-Key`, `Api-Key` and the `api_key` query parameter. It recognizes bare values, Bearer, Token and either part of Basic authentication. Change the lists with `WithCredentialHeaders` and `WithCredentialQueryParams`. Call the latter without arguments to disable query inspection. Redact query strings in access logs. Checks skip headers over 4 KiB and query strings over 8 KiB and consider up to 16 distinct candidates. They never read request bodies.

An identified client's GET receives the same value on each visit to that entry while the key and scenario stay unchanged. The first retained origin records the journey, route, scenario, issue time and client reference. It expires after the configured journey lifetime plus seven days from issuance. Reuse does not extend that deadline. Eviction can end recognition sooner. Utgard registers a credential only when its literal value appears in a final HTTP 200 body. Keep this field unencoded in custom renderers and apply transport compression outside Utgard. OpenAPI documents omit the credential. A failed save omits the field, or returns 503 when a response hook would have to run twice.

Compare `event.OriginRef` with `engine.ClientRef(id)`. `CrossClient` means two known references differ. Identity changes and key rotation can also explain a difference.

[Share state across replicas](../integrations/redis.md) · [Choose a temporary response](active-responses.md)
