# What happens when someone visits a decoy?

A **decoy** is a path you set aside because ordinary clients have no reason to call it. Utgard answers there with generated data.

| What you see | What it means |
|---|---|
| `/api/admin` | A discovery route where a journey can start |
| `messaging` | A scenario, the definition of a small fictional API |
| `conversations` | A resource, or kind of record |
| One conversation with an ID | A record |
| `messages` | A link to another record |
| `/api/v0/resources/…` | A continuation, a short reference to encrypted journey state |

A journey starts at depth zero. Each link adds one to the depth. Opening two links from the same record creates two branches at the same depth. You can refresh a link without starting over.

A **client** is whoever your service groups under one identifier. A client can start several journeys. Two clients can also share a link. That distinction matters when [investigating activity](investigations.md).

An **event** records what happened. A **signal** says that a measurement crossed a threshold. An **alert** is a notification you configure. A **decision** tells Utgard how to respond. You can use each layer without automatically blocking anyone.

[See the request flow](architecture.md) · [Browse the handbook](README.md)
