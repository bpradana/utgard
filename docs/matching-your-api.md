# Matching your API

If your API answers in `camelCase` and the decoy answers in `snake_case`, a careful visitor notices. A **host profile** makes decoys answer like the routes around them.

## Let Utgard learn it

`utgard learn` looks at saved responses and copies their *style*: names of the envelope and paging, field casing, ID style, headers and error bodies. It does not copy your whole API. Which fields a record has stays the business of the [record source](custom-records.md).

Install the command (Go 1.26 or later, or [a binary](../cmd/utgard/README.md#install)):

```sh
go install github.com/bpradana/utgard/cmd/utgard@v1.0.0-rc.1
```

**1. Save some responses** with `curl -i`. A list and a 404 are a good start. Add a single record and a 401, 403, 405 and 429 if you can. Use a local or staging service with invented data, not production.

```sh
curl -i http://127.0.0.1:8080/customers > list.http
curl -i http://127.0.0.1:8080/customers/nope > missing.http
```

`list.http`:

```text
HTTP/1.1 200 OK
Content-Type: application/json
Cache-Control: no-store
X-Request-Id: 8f1c

{"items":[{"id":"cus_Nffrf3","fullName":"Ana Example","createdAt":"2026-03-01T08:00:00Z"}],"meta":{"page":1,"perPage":20,"total":31}}
```

`missing.http`:

```text
HTTP/1.1 404 Not Found
Content-Type: application/json
Cache-Control: no-store
X-Request-Id: 8f1d

{"error":{"code":"customer_missing","message":"No such customer"}}
```

**2. Learn from them.**

```sh
utgard learn list.http missing.http > profile.json
```

The notes appear in your terminal:

```text
Header X-Request-Id has a value that is not saved. Add it to the profile by hand if it is constant.
The page query parameters are guesses from the response names. Check them.
The text of the 404 response is generic. Compare it with the host and edit it.
```

And this is `profile.json`:

```json
{
  "headers": {
    "Cache-Control": "no-store"
  },
  "errors": {
    "404": {
      "headers": {
        "Content-Type": "application/json"
      },
      "body": "{\"error\":{\"code\":\"not_found\",\"message\":\"Not Found\"}}\n"
    }
  },
  "list": {
    "data": "items",
    "page": "meta.page",
    "size": "meta.perPage",
    "total": "meta.total",
    "pageQuery": "page",
    "sizeQuery": "perPage"
  },
  "casing": "camel",
  "ids": {
    "style": "prefixed"
  },
  "mediaTypes": [
    "application/json"
  ]
}
```

**3. Finish it by hand.** Here, the 404 should say what your API says: `customer_missing` and `No such customer`.

**4. Look at the result.** With this profile, a `users` decoy answers in your style:

```json
{"items":[{"id":"usr_3GwiOGTlVibNCjN3X9QoZ8","name":"Gasestor Gubriafar","email":"gasestor.gubriafar@veasiadrol.internal","admin":false,"active":true,"createdAt":"2024-04-30T08:46:49Z"}],"meta":{"page":1,"perPage":1,"total":226}}
```

What still differs: the `X-Request-Id` header. Put the middleware that adds it [outside Utgard](frameworks.md#middleware-order).

### Check the file before you commit it

The command replaces values, but some *names* stay, and a name can be data. In `{"alice": {"code": 1}}`, the name is a user. Names with digits are left out, and unusual ones are counted in a note. Add `--strict` to keep only names that are common in errors and lists. Media types and a few well-known header values also stay as they are.

So read the profile, and delete the saved responses when you are done. When you edit the profile, do not paste in values that belong to one request or one customer, such as IDs, tokens or dates.

## Load it

```go
package decoys

import (
	"encoding/json"
	"os"

	"github.com/bpradana/utgard"
)

func LoadProfile(path string) (utgard.HostProfile, error) {
	var profile utgard.HostProfile

	content, err := os.ReadFile(path)
	if err != nil {
		return profile, err
	}

	return profile, json.Unmarshal(content, &profile)
}
```

Set the result as `Config.Profile`. `New` returns an error if something in it does not fit.

## Or write it by hand

| Setting | Changes | Without it |
|---|---|---|
| `headers` | Headers on every decoy answer | none |
| `errors` | Body and headers of 401, 403, 404, 405 and 429 | `{"error":"not found"}` and similar |
| `list` | Names of the list, page, size and total, or `bare` for a plain array | `data`, `page`, `page_size`, `total` |
| `casing` | `snake` or `camel` field names | `snake` |
| `ids.style` | `uuid`, `integer` or `prefixed` (`usr_7cDR2…`) | `uuid` |
| `keyPrefix` | Start of every decoy key | made from your secret, such as `xgr_live_` |
| `keyQuery` | Query parameters that can carry a key | none |
| `mediaTypes` | JSON media types to serve | `application/json` |

Two warnings:

- **Do not copy the key prefix of a real vendor.** Secret scanners would report your fake key to that company.
- **Choose the ID style once.** Changing it changes every ID.

## What decoys can imitate

| Your API has | Decoys |
|---|---|
| `snake_case` or `camelCase` | ✅ |
| A plain JSON array, or an envelope such as `{"data": […]}` | ✅ |
| Page numbers, at the top or one level below it, such as `meta.page` | ✅ |
| UUIDs | ✅ always version 4 |
| Integer or prefixed IDs | ✅ |
| Your fields | ✅ with [your own records](custom-records.md) |
| UUIDs of version 7 | ❌ |
| Cursor paging (`next_cursor`) | ❌ |
| Objects inside a record | ❌ values, lists and references only |
| XML or other formats | ❌ |

If your API uses something from the last rows, a tripwire or a locked decoy still works well, because it shows little.

## Compare

Put a real 404 and a decoy 404 side by side. This example uses the decoy `/api/admin/users` and UUIDs:

```sh
diff <(curl -si http://127.0.0.1:8080/nope) <(curl -si http://127.0.0.1:8080/api/admin/users/00000000-0000-4000-8000-000000000000)
```

Only the date and request-specific headers should differ. Headers that your app adds to each answer are missing when that middleware runs *inside* Utgard. Move it outside, or add the header to the profile.

**Next:** [Your own records](custom-records.md), or go on to [Signals and alerts](alerts.md)
