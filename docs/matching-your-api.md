# Matching your API

If your API answers in `camelCase` and the decoy answers in `snake_case`, a careful visitor notices. A **host profile** makes decoys answer like the routes around them.

## Let Utgard learn it

Install the command (Go 1.26 or later):

```sh
go install github.com/bpradana/utgard/cmd/utgard@v1.0.0-rc.1
```

Save some responses of your own API with `curl -i`. A list, a single record and a 404 are a good start. Add a 401, 403, 405 and 429 if you can.

```sh
curl -i https://api.example.com/customers > list.http
curl -i https://api.example.com/customers/nope > missing.http

utgard learn list.http missing.http > profile.json
```

For a list like this:

```json
{"items":[{"id":"cus_Nffrf3","fullName":"Ana"}],"meta":{"page":1,"perPage":20,"total":31}}
```

you get a profile like this:

```json
{
  "headers": {"Cache-Control": "no-store"},
  "errors": {"404": {"body": "{\"error\":{\"code\":\"not_found\",\"message\":\"Not Found\"}}\n"}},
  "list": {
    "data": "items",
    "page": "meta.page", "size": "meta.perPage", "total": "meta.total",
    "pageQuery": "page", "sizeQuery": "perPage"
  },
  "casing": "camel",
  "ids": {"style": "prefixed"}
}
```

The command keeps the structure and replaces the values. It also prints notes about everything that needs your eyes. The most common ones:

- **Error texts are generic.** Write the exact text of your API into `errors`.
- **The page parameters are a guess.** Check `pageQuery` and `sizeQuery`.

- **Names can be data too.** In `{"alice": {"code": 1}}`, the name is a user. Names with digits are left out, and unusual ones are counted in a note. Add `--strict` to keep only names that are common in errors and lists.

Read the file before you commit it, as with any file made from real responses.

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

## Compare

Put a real answer and a decoy answer side by side:

```sh
diff <(curl -si https://api.example.com/nope) <(curl -si https://api.example.com/api/admin/users/00000000-0000-4000-8000-000000000000)
```

Only the date and request-specific headers should differ. Headers that your app adds to each answer are missing when that middleware runs *inside* Utgard. Move it outside, or add the header to the profile.
