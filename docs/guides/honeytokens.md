# Recognize a copied credential

A honeytoken is a fictional credential with no permissions. If someone submits it to another endpoint, you can connect that request to the journey that issued it.

Add `utgard.WithHoneytokens("configuration")` to an engine with the default routes and scenario selection. Wrap the whole application in middleware. Register an [observer](../observability.md).

1. In a local test, GET `/api/config`. Its entry record now contains `fields.api_key`.
2. Submit that value to your local health handler in `X-API-Key`. Avoid recording the value in logs or shell history.
3. Look for `honeytoken_used`. Without a response policy the real handler still runs. Keep ordinary authentication in place.

The default headers are `Authorization` and `X-API-Key`. A Bearer prefix is accepted. `WithCredentialHeaders` replaces the list. Only GET issues a token, and only on enabled scenario entry records.

Each live journey gets a distinct value. The store records its digest key, journey, scenario and, when known, a reference to the first issuing client. Recognition lasts until seven days after journey expiry, subject to store availability and retention. A failed save omits the field.

Compare `event.OriginRef` with `engine.ClientRef(id)`. `CrossClient` means two known references differ. Identity changes and key rotation can also explain a difference.

[Share state across replicas](../integrations/redis.md) · [Choose a temporary response](active-responses.md)
