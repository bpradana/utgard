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

A decoy with `Issues: true` shows a **decoy key** on each record. It looks like an ordinary API key, such as `xgr_live_1KU2G3…`, and it contains its own origin in encrypted form: which decoy, which record and which 30 days. When a key comes back, Utgard knows exactly where it leaked.

A response with a key tells caches not to store it (`Cache-Control: no-store`), unless your profile already has `no-store`, `no-cache` or `private`.

A decoy with `Requires: 1` is **locked**. It answers 401 until a visitor sends a key from decoy 1. This gives the visitor a reason to use the key.

Utgard looks for keys on *every* request, including those to your real routes. It reads the `Authorization`, `X-Api-Key` and `Api-Key` headers, and the query parameters you name in `KeyQuery`. Finding one only creates an event. Your app gets the request unchanged and decides by itself.

## Signals

Each decoy request creates an **event**. Some behavior stands out, and then the event has a **signal**:

| Signal | In plain words |
|---|---|
| `decoy_key_used` 🔴 | Someone used a key that only a decoy gives away |
| `key_shared_across_clients` | Several clients used the same key. Everyone who opens a record sees the same key, so this does not prove that they work together. |
| `exploration` | One client read its third different record |
| `nonsense_probe` | A client guessed a path or an ID that we never showed |
| `burst` | 10 decoy requests in 10 seconds |
| `first_touch` | A client reached a decoy for the first time in 72 hours |

The red one is **critical**. It does not depend on a guess or a score: the key exists nowhere else. [Signals and alerts](alerts.md) explains what to do about each.

## When something goes wrong

Your app matters more than any decoy, so Utgard is built to get out of the way:

| If… | then… |
|---|---|
| Utgard fails before it knows whether a path is a decoy | the request goes to your app |
| a decoy fails while it answers | the visitor gets an ordinary 404 |
| your alert code is slow | events wait in a queue, and requests do not |
| the queue is full | new events are dropped and counted. Critical events have their own queue. |
| Redis is down | each replica continues on its own |

## What Utgard cannot see

Visitors who never touch a decoy are invisible to it. It is one alarm in the house and does not replace the locks.
