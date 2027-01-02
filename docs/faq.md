# Questions and problems

## Questions

**Can a real user hit a decoy?**
Only if they type the path. Choose paths that nobody uses, and do not link to them.

**Can someone use a decoy key to get into my app?**
Utgard never grants access to your routes. Your own sign-in checks the key, does not know it, and refuses it.

**Can an attacker tell that it is Utgard?**
We try to make that hard: no fixed names, IDs or headers, and no text that two deployments share. Nobody can promise it is impossible. A person who studies your decoys for long enough may get suspicious. They have already rung the bell by then.

**Does it catch AI agents?**
It notices anyone who uses a decoy, whether that is a person, a script or an agent. We make no claims about a particular tool. Utgard looks at what a client does and never at its `User-Agent`.

**Does it slow my API down?**
Hardly. Checking a request takes well under a microsecond with `net/http`, Chi, Gin and Echo, and about one with Fiber. The measured numbers are in the [release check](release-check.md).

**Is this legal?**
Logging visits to your own service is common, but rules on personal data differ. An IP address can be personal data. Ask whoever handles privacy in your company.

**Does it strike back?**
No. It never runs anything on a visitor's machine.

## Problems

**My decoy returns my app's own 404.**
Utgard did not see the request or does not own the path. Check that the middleware wraps the whole app, that the path is in `engine.Routes()`, and that there is no slash at the end. `/api/admin/users/` belongs to your app, unless the decoy is a `Tree`.

**My decoy returns my sign-in page or a 401 that is not mine.**
Your sign-in runs before Utgard. Put Utgard outside it. If the decoy has `Requires`, a 401 is correct until you send a key.

**There is no `api_key` in the list.**
That is intended. Open a single record of a decoy with `Issues: true`.

**My decoy key does not open the locked decoy.**
`Requires` must be the `ID` of the decoy that showed the key, and the key must be younger than 60 days. Both replicas need the same secret.

**Every visitor has the same address.**
You are behind a proxy. Set [`Identify`](blocking.md#get-identify-right).

**I get no alerts.**
Use a key yourself and look at `engine.Stats().DroppedEvents`. With the `alerts` package, look at its `Stats()` as well: `Suppressed` means cooldown, `Limited` means rate limit, and `Failed` means the notifier returned an error.

**`New` says "no other decoy or trap issues the required key".**
The decoy in `Requires` needs `Issues: true`.

**`New` says "no visitor can reach the keys of these decoys".**
The listed decoys only require each other's keys. Leave at least one of them open.

**`New` says "a Decide function requires an Identify function".**
Blocking without knowing who is who is dangerous. See [Blocking](blocking.md).

**IDs or names changed after a deployment.**
The secret, the ID style or the source changed. See [Change the secret](production.md#change-the-secret).
