# How it works

Utgard is a middleware. It sits in front of your app and looks at each request:

```mermaid
flowchart LR
    R([Request]) --> K{Carries a<br>decoy key?}
    K -->|yes| C[🔴 Critical event]
    C --> P
    K -->|no| P{Path is<br>a decoy?}
    P -->|no| A[Your app]
    P -->|yes| D[Fictional answer]
    D --> E[Event]
```

## Decoys

A **decoy** is a path that you choose, such as `/api/admin/users`. Utgard answers it with a list of fictional records. Each record also has its own page below it, such as `/api/admin/users/{id}`.

The records do not exist anywhere. Utgard calculates them from your secret when someone asks. That has nice effects:

- There is no database to fill or clean.
- The same page shows the same records tomorrow, and on every replica with the same secret.
- Another deployment shows other names, IDs, keys and counts.

## Keys

A decoy with `Issues: true` shows a **decoy key** on each record. It looks like an ordinary API key, such as `xgr_live_1KU2G3…`, and it contains its own origin in encrypted form: which decoy, which record and which 30 days. When a key comes back, Utgard knows exactly which record it came from. It does **not** know who took it: everyone who opens that record sees the same key.

How long does a key work?

| | |
|---|---|
| **It opens the locked decoy** | in its own 30-day window and the next one. That is 30 to 60 days, depending on the day it was shown. |
| **It is recognized** and raises `decoy_key_used` | for as long as you keep the secret, in `Secret` or `PreviousSecrets` |
| **Utgard remembers who used it** | for 60 days after the last use |

A response with a key tells caches not to store it (`Cache-Control: no-store`), unless your profile already has `no-store`, `no-cache` or `private`.

A decoy with `Requires: 1` is **locked**. It answers 401 until a visitor sends a key from decoy 1. This gives the visitor a reason to use the key.

Utgard looks for keys on *every* request, including those to your real routes. It reads the `Authorization`, `X-Api-Key` and `Api-Key` headers, and the query parameters you name in `KeyQuery`. It does not look in bodies, cookies or other headers. Finding one only creates an event. Your app gets the request unchanged and decides by itself.

## What happens now, and what happens later

```mermaid
flowchart TD
    A([Request]) --> B[Utgard]
    B --> C{Decoy path?}
    C -->|yes| D[Fictional answer]
    C -->|no| E[Your app]
    B -. later .-> F[Detection<br>with Redis, if you use it]
    F --> G[Your Observer<br>logs, metrics, chat]
    F --> H[Your Decide<br>optional]
```

The dotted part runs in the background, and the visitor does not wait for it. Three pieces of *your* code do run inside a request, so keep them fast: `Identify`, a custom `Source` and traps.

## Signals

Each decoy request creates an **event**. Some behavior stands out, and then a **signal** follows:

| Signal | In plain words |
|---|---|
| `decoy_key_used` 🔴 | Someone used a key that only a decoy gives away |
| `key_shared_across_clients` | Several clients used the same key. Everyone who opens a record sees the same key, so this does not prove that they work together. |
| `exploration` | One client read its third different record |
| `nonsense_probe` | A client guessed a path or an ID that we never showed |
| `burst` | 10 decoy requests in 10 seconds |
| `first_touch` | A client reached a decoy for the first time in 72 hours |

The red one is **critical**. It does not depend on a guess or a score: the key exists nowhere else. It proves that the key was used, not who the person is or that they got into your app. [Signals and alerts](alerts.md) explains what to do about each.

If you work with events in code, five details matter:

- One request can send several events: one for the request itself, and one more for each signal it causes.
- `Signal` is empty for an ordinary decoy request.
- `Decoy` is 0 on a real route *and* on a trap. `Status` is 0 when your app or a trap answered.
- Critical events can overtake others, and events can be lost when a queue is full. So they are not a complete timeline. Your access log is.
- `Method` is a known HTTP method, or `other` if the client made one up.

## When something goes wrong

Your app matters more than any decoy, so Utgard is built to get out of the way:

| If… | then… |
|---|---|
| Utgard panics before it knows whether a path is a decoy | the request goes to your app |
| a decoy fails while it answers | the visitor gets an ordinary 404 |
| your alert code is slow | events wait in a queue, and requests do not |
| a queue is full | new events are dropped and counted. Critical events have their own lane. |
| Redis is down | each replica continues on its own |
| your `Identify` panics | the client counts as unknown and is never blocked |

These are the failures we test. They cannot protect you from everything: an `Identify` or a `Source` that hangs also hangs the request, and a server without memory is in trouble with or without Utgard. If you turn on [blocking](blocking.md), refusing real requests is the whole point.

## What Utgard cannot see

Visitors who never touch a decoy are invisible to it. It is one alarm in the house and does not replace the locks.

**Next:** [Choosing decoys](choosing-decoys.md)
