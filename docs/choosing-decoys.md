# Choosing decoys

A good decoy is a path that no honest user has a reason to open, and that a curious intruder cannot resist.

## Find a free spot

1. **List your real routes,** from your router or your API description. Look for an area that has none.
2. **Search your access logs,** as far back as you can. An old client or a partner may still use a path that your code forgot.
3. **Ask** the teams whose clients call your API.
4. **Start with two decoys,** not twenty. The key on the table, below, is a good pair.
5. **Check that real routes still answer,** in staging and after the deployment.
6. **Write the paths down** where your team looks before it adds a route. If someone later builds a real `/api/admin/settings`, the decoy hides it.

## Good places

- **Next to something real.** If your API lives under `/api/v2`, then `/api/v2/admin/users` fits in. `/wp-admin` in a Go service does not.
- **Things that sound valuable:** admin lists, settings, internal services, audit logs, exports.
- **Names in your own style.** If you write `/user-groups`, do not add `/auditEvents`.

## Places to avoid

- Any path that your app, a client, a partner or a health check uses. Search your access logs first.
- Real sign-in pages, or anything that a real user is likely to reach by accident.
- Links in your website or public docs. Do not point real people at a decoy.
- `robots.txt` entries, unless you are happy to hear from every crawler.

## Tripwire or key on the table?

| | Tripwire | Key on the table |
|---|---|---|
| You need | one decoy | two decoys |
| It tells you | someone looked here | someone took a fake key and *tried* it |
| Innocent explanations | many: scanners, typos, colleagues | few |
| Good for | a quiet list to read once a week | an alert that may wake someone |

Both work only if a visitor finds the decoy.

## Three recipes

**One tripwire.** The smallest useful setup. Any visit is interesting.

```go
[]utgard.Decoy{
	{Path: "/api/admin/users", Kind: "users", ID: 1},
}
```

**The key on the table.** The best first setup, because it gives you critical alerts.

```go
[]utgard.Decoy{
	{Path: "/api/admin/settings", Kind: "settings", ID: 1, Issues: true},
	{Path: "/api/admin/services", Kind: "services", ID: 2, Requires: 1},
}
```

**A whole fake area.** With `Tree`, Utgard answers everything below a path. Unknown paths get your normal 404, and a guess becomes a `nonsense_probe`.

```go
[]utgard.Decoy{
	{Path: "/internal/users", Kind: "users", ID: 1, Tree: true},
}
```

Use `Tree` only where your app has no routes at all.

## The four kinds of records

| `Kind` | A record has |
|---|---|
| `users` | name, email, admin and active flags |
| `services` | name, internal address, owner |
| `settings` | name, service, timeout, who changed it |
| `audit_events` | who, which service, from which address, allowed or not |

Records refer to each other by ID. An ID in `audit_events` leads to a user, if you also have a `users` decoy. You can also [bring your own records](custom-records.md).

## Which requests does a decoy own?

For a decoy at `/api/admin/users`:

| Request | Who answers |
|---|---|
| `GET /api/admin/users` | the decoy |
| `GET /api/admin/users/{something shaped like an ID}` | the decoy: a record, or 404 if it does not exist |
| `GET /api/admin/users/export` | your app |
| `GET /api/admin/users/` with a slash at the end | your app |
| `GET /api/admin/users/{id}/roles` | your app |
| `POST /api/admin/users` | the decoy, with 405 |
| Anything below it, with `Tree: true` | the decoy, with 404 for unknown paths |

**The ID style decides what is "shaped like an ID":**

| `ids.style` | Looks like an ID | Watch out for |
|---|---|---|
| `uuid` (default) | any UUID | almost nothing |
| `integer` | any number without a leading zero | real routes such as `/reports/2026` below a decoy at `/reports` |
| `prefixed` | a short prefix, `_` and 22 letters or digits | almost nothing |

If the same path exists in your app, the decoy wins and your route is hidden. Utgard cannot see your router, so this check is yours.

## Rules worth knowing

- **IDs are forever.** `ID` is part of every key. Give each decoy its own number, and never reuse the number of a decoy that you removed.
- **Your routes below a decoy keep working.** A decoy at `/api/admin` owns `/api/admin/{id}` only when that part looks like a record ID. `/api/admin/login` still goes to your app. A real route whose last part is itself such an ID would be hidden, so do not put a decoy above one.
- **Decoys are read-only.** `GET` and `HEAD` work. Other methods get 405.
- **Check your list at startup.** `engine.Routes()` returns every path that Utgard owns. Log it, and compare it with your router.

**Next:** [Matching your API](matching-your-api.md)
