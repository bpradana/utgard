# Questions and problems

## Questions

**Can a real user hit a decoy?**
It is unlikely, but it can happen: a typo, an old client, a scanner or a colleague. Choose [paths that nobody uses](choosing-decoys.md#find-a-free-spot), and do not link to them. That is why a visit alone is only an Info message.

**Can someone use a decoy key to get into my app?**
Utgard never lets anyone in. Your own sign-in decides, as it does for any made-up key, so a protected route refuses it. A route that is open to everyone stays open.

**Can an attacker tell that it is Utgard?**
We try to make that hard: no fixed names, IDs or headers, and no text that two deployments share. Nobody can promise it is impossible. A person who studies your decoys for long enough may get suspicious. They have already rung the bell by then.

**Does it catch AI agents?**
It notices anyone who uses a decoy, whether that is a person, a script or an agent. We make no claims about a particular tool. Utgard looks at what a client does and never at its `User-Agent`.

**Does it slow my API down?**
Hardly. Checking a request takes well under a microsecond with `net/http`, Chi, Gin and Echo, and about one with Fiber. [The numbers](performance.md)

**Is this legal?**
Logging visits to your own service is common, but rules on personal data differ. An IP address can be personal data. Ask whoever handles privacy in your company.

**Does it strike back?**
No. It never runs anything on a visitor's machine.

**What does a critical alert prove?**
That someone sent a key which exists only in your decoy. It does not prove that they got into your app. [What to do](alerts.md#when-it-rings)

**Do I need a server, a port, a database or Redis for it?**
No. Utgard runs inside your app. Redis is useful when several replicas should count and block together.

**Can it block a real user by accident?**
Not by default, because it only watches. If you turn on [blocking](blocking.md), yes: for example, when several people share one address. You can [undo a block](blocking.md#undo-a-block).

**Can I stop blocking without a deployment?**
Yes, with `engine.SetEnforcement(ctx, false)`. With Redis, one call reaches every replica.

**Does it read request bodies?**
No. Only an optional [trap](../experimental/arcade/README.md) reads them, on its own paths.

**Where does it look for decoy keys?**
In the `Authorization` header (after any scheme, and as the user name or password of Basic), in `X-Api-Key` and `Api-Key`, and in the query parameters you name in `KeyQuery`. Not in bodies, cookies or other headers.

**Do decoy keys expire?**
They stop opening the locked decoy after 30 to 60 days. Utgard still recognizes them for as long as it has the secret. [Keys](how-it-works.md#keys)

**My chat or log service is down. Does my API suffer?**
No. Events wait in a queue outside the request. When it is full, new ones are dropped and counted.

**Does it work with WebSockets and streaming?**
Your real routes get the original request and response, so they work as before. Decoys themselves answer only with JSON.

**Can each of my services have its own decoys?**
Yes. Give each service its own secret too, and then a key tells you which service it came from.

**Can I use the command without the library?**
It runs, but its output is only useful for the library. The [command](../cmd/utgard/README.md) writes a profile and serves nothing.

**What happens when I change the secret?**
Visitors see new names and keys, and active blocks are forgotten. [The full list](production.md#change-the-secret)

**Why is it called Utgard?**
In Norse myth, Thor once visited **Utgard**, the castle of a giant king. The king offered him some easy contests. Empty this drinking horn. Lift my cat. Wrestle my old nurse. The strongest of the gods failed at all three.

The next morning the king told him the truth. The horn was connected to the sea. The cat was the serpent that circles the world. The old woman was Old Age, and nobody beats her. Thor raised his hammer, but the castle was gone. There was only an empty plain.

That is this library: a place that looks real and keeps a visitor busy with things that are not what they seem, while you watch. The name means roughly "outer yard", the land outside the fence, and that is where your decoys stand. The logo tells the same story: a U with one solid wall, and one that is only an illusion.

## Problems

**`go get` says "found, but does not contain package".**
This happens when `GOPRIVATE` or `GONOPROXY` is set, which is common in companies, and the Utgard core is already on your machine. Go then looks for the adapter inside the core and stops. Download the adapter first, and then add it:

```sh
go mod download github.com/bpradana/utgard/adapters/gin@v1.0.0-rc.3
go get github.com/bpradana/utgard/adapters/gin@v1.0.0-rc.3
```

**An example does not compile.**
Name the version: `go get github.com/bpradana/utgard@v1.0.0-rc.3`. Go does not pick a release candidate by itself. All Utgard modules in your `go.mod` must come from the same release. [Modules and versions](configuration.md#modules-and-versions)

**My decoy returns my app's own 404.**
Utgard did not see the request or does not own the path. Check that the middleware wraps the whole app, that the path is in `engine.Routes()`, and that there is no slash at the end. `/api/admin/users/` belongs to your app, unless the decoy is a `Tree`.

**My decoy returns my sign-in page or a 401 that is not mine.**
Your sign-in runs before Utgard. Put Utgard outside it. If the decoy has `Requires`, a 401 is correct until you send a key.

**There is no `api_key` in the list.**
That is intended. Open a single record of a decoy with `Issues: true`.

**My decoy key does not open the locked decoy.**
`Requires` must be the `ID` of the decoy that showed the key, and the key must come from the current or the previous 30-day window. Every replica needs the same secret.

**Every visitor has the same address.**
You are behind a proxy. Set [`Identify`](blocking.md#get-identify-right).

**I get no alerts.**
Is `Observer` set? Without it, events are discarded. Then use a decoy key yourself and follow [Where did my alert go?](alerts.md#where-did-my-alert-go). It also shows how to tell a lost event from a suppressed message.

**`New` says "no other decoy or trap issues the required key".**
The decoy in `Requires` needs `Issues: true`.

**`New` says "no visitor can reach the keys of these decoys".**
The listed decoys only require each other's keys. Leave at least one of them open.

**`New` says "a Decide function requires an Identify function".**
Blocking without knowing who is who is dangerous. See [Blocking](blocking.md).

**IDs or names changed after a deployment.**
The secret, the ID style or the source changed. See [Change the secret](production.md#change-the-secret).
