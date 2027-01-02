# Configuration

Everything is one `utgard.Config`. Only `Secret` and `Decoys` are required.

## Config

| Field | What it does | Default |
|---|---|---|
| `Secret` | At least 32 random bytes. Decides all records, IDs and keys. | required |
| `PreviousSecrets` | Old secrets whose IDs and keys still count. [Change the secret](production.md#change-the-secret) | none |
| `Decoys` | The fake routes, see below. | required |
| `Profile` | How answers look. [Matching your API](matching-your-api.md) | plain JSON |
| `Source` | Where records come from. [Your own records](custom-records.md) | built-in |
| `Observer` | Receives events, one at a time and outside the request. [Alerts](alerts.md) | events are discarded |
| `Identify` | Names the client of a request. [Get it right](blocking.md#get-identify-right) | IPv4 address, or the /64 network of an IPv6 address |
| `Decide` | Returns a decision after a signal. Needs `Identify`. [Blocking](blocking.md) | only observe |
| `Store` | Shares signals and decisions between replicas. [Redis](../integrations/redis/README.md) | memory of each replica |
| `Traps` | Optional extra routes, such as [arcade](../experimental/arcade/README.md). | none |
| `Limits` | Bounds memory, see below. | see below |

## Decoy

| Field | What it does |
|---|---|
| `Path` | A literal path such as `/api/admin/users`, without a slash at the end or `{…}` |
| `Kind` | `users`, `services`, `settings`, `audit_events`, or a kind of your own source |
| `ID` | Your number for this decoy, from 1 to 65,535. Never reuse one. |
| `Issues` | Shows a decoy key on each single record |
| `Requires` | The `ID` of the decoy whose key opens this one. 0 means open. |
| `Tree` | Also owns every path below `Path` |
| `EnvelopeFields` | Replaces the [constant fields](matching-your-api.md#fields-around-every-answer) of the profile for this decoy. New after `v1.0.0-rc.2`. |

## What visitors can request

| Request | Answer |
|---|---|
| `GET {path}` | A page of 20 records. `page` and `page_size` change it, with at most 100 on a page. |
| `GET {path}/{id}` | One record |
| `HEAD` of these | The same headers without a body |
| Any other method | 405 |
| A locked decoy without the right key | 401 |
| An ID that does not exist | 404 |

The profile can rename `page` and `page_size`, and sets the text of every error.

## Limits

| Field | What it bounds | Default |
|---|---|---|
| `Clients` | Clients to remember. The one not seen for the longest time is forgotten first. | 65,536 |
| `Events` | Waiting events in each queue. There is one queue for detection and one for the observer, and critical events have their own lane of this size in both. | 1,024 |

## Engine

| Method | Use it to |
|---|---|
| `Middleware(next)` | wrap your handler. Frameworks use an [adapter](../adapters). |
| `Routes()` | list every path that Utgard owns |
| `Warnings()` | find settings that make decoys weaker. Log them at startup. |
| `Stats()` | read dropped events, and whether the shared store fails |
| `Release(ctx, client)` | [let one client back in](blocking.md#undo-a-block). |
| `SetEnforcement(ctx, enabled)` | turn all blocking off or on |
| `Close(ctx)` | deliver waiting events at shutdown |

## Fixed values

These have no setting:

| | |
|---|---|
| A key opens its decoy for | its 30-day window and the one after it, so 30 to 60 days |
| A key is remembered for | 60 days after its last use |
| A client is remembered for | 72 hours |
| `exploration` needs | 3 different records |
| `burst` needs | 10 decoy requests in 10 seconds |

## Modules and versions

Install only what you use, and name the version.

| Module | Needs Go | Version |
|---|---|---|
| `github.com/bpradana/utgard`, with `alerts` | 1.25 | `v1.0.0-rc.2` |
| `…/adapters/` `chi`, `echo`, `fiberv2`, `fiberv3`, `gin` | 1.26 | `v1.0.0-rc.2` |
| `…/integrations/` `otel`, `prometheus`, `redis`, `telegram`, `zap`, `zerolog` | 1.26 | `v1.0.0-rc.2` |
| `…/cmd/utgard` | 1.26 | `v1.0.0-rc.2` |
| `…/experimental/` `arcade`, `orgsim` | 1.26 | `v0.1.1` |

"Needs Go" is the oldest version that works. We develop and test with Go 1.27. Use modules from the same release together.

Name the version in `go get`, because Go does not pick a release candidate by itself. If `go get` does not find an adapter or integration, see the [questions](faq.md).
