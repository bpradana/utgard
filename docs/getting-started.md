# Getting started

In ten minutes you will run a small service with two decoys, play the attacker, and see the alert.

You need Go 1.25 or later, `curl` and `openssl`. Everything stays on your own machine.

*In a hurry? [The demo in the README](../README.md#try-it-in-one-minute) plays the same story by itself.*

## 1. Create a service

```sh
mkdir utgard-demo && cd utgard-demo
go mod init example.com/demo
go get github.com/bpradana/utgard@v1.0.0-rc.1
```

Save this as `main.go`:

```go
package main

import (
	"context"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/bpradana/utgard"
)

func main() {
	secret, err := hex.DecodeString(os.Getenv("UTGARD_SECRET"))
	if err != nil {
		log.Fatal(err)
	}

	engine, err := utgard.New(utgard.Config{
		Secret: secret,
		Decoys: []utgard.Decoy{
			// Each setting shows a fake key…
			{Path: "/api/admin/settings", Kind: "settings", ID: 1, Issues: true},
			// …and the key opens this decoy.
			{Path: "/api/admin/services", Kind: "services", ID: 2, Requires: 1},
		},
		Observer: utgard.ObserverFunc(logSignal),
	})
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              "127.0.0.1:8081",
		Handler:           engine.Middleware(application()),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Print("listening on http://", server.Addr)
	log.Fatal(server.ListenAndServe())
}

// logSignal prints what stands out. Ordinary decoy requests have no signal.
func logSignal(_ context.Context, event utgard.Event) {
	if event.Signal != "" {
		log.Printf("%s from %s, critical: %t", event.Signal, event.Client, event.Critical)
	}
}

// application is your real service. It knows nothing about decoys.
func application() http.Handler {
	routes := http.NewServeMux()

	routes.HandleFunc("GET /hello", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, "hello\n")
	})

	routes.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer my-real-token" {
			http.Error(w, "please sign in", http.StatusUnauthorized)

			return
		}

		answer(w, "your real orders\n")
	})

	return routes
}

func answer(w io.Writer, text string) {
	_, err := io.WriteString(w, text)
	if err != nil {
		log.Print(err)
	}
}
```

Start it. Stop it later with Ctrl+C.

```sh
UTGARD_SECRET="$(openssl rand -hex 32)" go run .
```

You now have four routes:

| Path | Real? | What it does |
|---|---|---|
| `/hello` | yes | Open to everyone |
| `/orders` | yes | Needs your real token |
| `/api/admin/settings` | no | Open. Each record shows a fake key. |
| `/api/admin/services` | no | Locked. Opens with a fake key from a setting. |

Leave it running and open a second terminal.

## 2. Check that the real app still works

```sh
curl http://127.0.0.1:8081/hello    # hello
curl http://127.0.0.1:8081/orders   # please sign in
curl -H "Authorization: Bearer my-real-token" http://127.0.0.1:8081/orders   # your real orders
```

Utgard passed these requests on. The first terminal stays quiet.

## 3. Play the attacker

Your names, IDs and keys will differ from the ones below. They come from your secret, so no two deployments look the same.

**Try the locked door.**

```sh
curl http://127.0.0.1:8081/api/admin/services
```

The answer has status 401:

```json
{"error":"unauthorized"}
```

**Look at the open one.**

```sh
curl "http://127.0.0.1:8081/api/admin/settings?page_size=1"
```

Status 200, with a list of one record:

```json
{"data":[{"id":"25f0ee95-920b-42d4-883b-72f2419607bf","name":"drudelas_ceabeaniar","service_id":"918a6e1e-2ca3-4e5d-a531-4ef9902050b7","enabled":false,"timeout_seconds":45,"updated_by":"ac135f29-6889-4fdc-9b51-c015370bde0a","updated_at":"2024-05-07T21:51:45Z"}],"page":1,"page_size":1,"total":8}
```

**Open one record.** Put the `id` from *your* list in the path:

```sh
curl http://127.0.0.1:8081/api/admin/settings/YOUR-ID
```

```json
{"id":"25f0ee95-920b-42d4-883b-72f2419607bf","name":"drudelas_ceabeaniar","service_id":"918a6e1e-2ca3-4e5d-a531-4ef9902050b7","enabled":false,"timeout_seconds":45,"updated_by":"ac135f29-6889-4fdc-9b51-c015370bde0a","updated_at":"2024-05-07T21:51:45Z","api_key":"mcc_live_5GxcbBZJ6Sf5uNHSb3eEwH"}
```

There is the bait: `api_key`. It is invented and opens nothing real. The list does not show it, just as a careful API would not.

**Take the bait.** Put *your* key in this request:

```sh
curl -H "Authorization: Bearer YOUR-KEY" http://127.0.0.1:8081/api/admin/services
```

The door opens, with more invented records behind it. Now look at the first terminal:

```text
2027/01/02 14:58:39 first_touch from 127.0.0.1, critical: false
2027/01/02 14:58:40 decoy_key_used from 127.0.0.1, critical: true
```

That is the whole idea. This key exists only in that decoy, so now you know that someone took it from there and tried it.

## 4. Use the key on a real route

```sh
curl -H "Authorization: Bearer YOUR-KEY" http://127.0.0.1:8081/orders
```

Your app says `please sign in`, because it does not know this key. And you get a second critical alert: Utgard notices its keys on real routes too, but never lets anyone in with them.

On `/hello` the same key gives you `hello` and an alert. That route is open to everyone, with or without a key.

## The short way

Tired of copying? This finds a record, takes its key and uses it:

```sh
BASE=http://127.0.0.1:8081
ID=$(curl -s "$BASE/api/admin/settings?page_size=1" | sed 's/.*"data":\[{"id":"\([^"]*\)".*/\1/')
KEY=$(curl -s "$BASE/api/admin/settings/$ID" | sed 's/.*"api_key":"\([^"]*\)".*/\1/')
curl -i -H "Authorization: Bearer $KEY" "$BASE/api/admin/services?page_size=1"
curl -i -H "Authorization: Bearer $KEY" "$BASE/orders"
```

## Next

**[How it works](how-it-works.md)** explains what you just saw. Then:

- [Choosing decoys](choosing-decoys.md) helps you pick paths for your own service.
- [Frameworks](frameworks.md) shows where Utgard goes in Gin, Echo, Chi and Fiber.
- [Signals and alerts](alerts.md) gets this message out of the terminal and into your chat.
