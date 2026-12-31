# Respond temporarily to a client

Start by observing. A discovery might come from an internal scanner. Review who shares each [client identity](client-identity.md) and decide which clients should be exempt.

This policy fragment asks a client to sign in again only after use of a [honeytoken](honeytokens.md). Add it to `utgard.New` with the token option and either `WithClientID` or `WithTrustedProxies`. Import `context` and `time`.

```go
utgard.WithAllowlist(func(id string) bool { return id == "internal-check" }),
utgard.WithOnHit(func(ctx context.Context, event utgard.Event) utgard.Decision {
	if event.Kind == "honeytoken_used" {
		return utgard.Decision{Action: utgard.Reauthenticate, TTL: 15 * time.Minute}
	}
	return utgard.Decision{}
}),
```

Use a trusted identity for the exemption. The allowlist skips decisions while observation and generation limits continue.

| Action | Effect on every route covered by middleware |
|---|---|
| `Reauthenticate` | 401 with a default `WWW-Authenticate: Bearer` challenge. Use `WithResponseHook` to match your application’s sign-in scheme. |
| `Throttle` | 429 with `Retry-After: 1` throughout the decision |
| `Block` | 403 |
| `Delay` | Wait 2 to under 4 seconds, then continue. Cancellation returns 408. |

Discovery and rejected entry methods except OPTIONS can affect subsequent requests. Check `event.Kind` for `method_not_allowed` and `event.Method` for the verb. Token recognition runs before dispatch, so a saved decision can affect the request carrying the token. A zero decision leaves existing state alone. A nonpositive TTL on an action defaults to 15 minutes.

At most eight requests wait at once by default. Change this with `WithDelayLimit`. Excess requests skip the delay. State lookups can fail open. Maintain independent access controls.

Test with two identities, an allowlisted client and a short expiry. Confirm the real handler becomes reachable again. For an immediate rollback, remove the hit callback from all instances.
