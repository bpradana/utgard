# Match your API's response format

Suppose your clients expect `data` and `cursor`. A renderer receives a record before serialization. This complete helper returns an option you can pass to `utgard.New`.

```go
package server

import (
	"encoding/json"

	"github.com/bpradana/utgard"
)

func envelope() utgard.Option {
	return utgard.WithRenderer("application/json", func(r utgard.Record) ([]byte, error) {
		return json.Marshal(map[string]any{
			"data":   r.Fields,
			"cursor": r.Links["next"],
			"links":  r.Links,
		})
	})
}
```

Keep the other links if you want visitors to reach related records. `Fields` may contain numbers, arrays or objects. `Scenario` and `Page` are available to your code and omitted from default JSON.

For headers and error bodies, add these options to the same constructor. This example replaces the header map and changes the 404 body.

```go
utgard.WithHeaders(map[string]string{"Cache-Control": "no-store"}),
utgard.WithResponseHook(func(req utgard.Request, res *utgard.Response) {
	if res.Status == 404 {
		res.ContentType = "application/json"
		res.Body = []byte(`{"message":"missing"}`)
	}
}),
```

Hooks run before the final size check and HEAD body removal. Keep callbacks fast and safe for concurrent use. Compare success, invalid-link, method and preflight responses with your host. Check [media selection](../reference/http-behavior.md) separately for browsers and API clients.
