<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img src="docs/assets/logo-light.svg" alt="utgard" width="380">
  </picture>
</p>

<h3 align="center">Decoy API routes that tell you when someone is snooping.</h3>

<p align="center">
  <a href="https://github.com/bpradana/utgard/actions/workflows/ci.yml"><img src="https://github.com/bpradana/utgard/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
  <a href="https://pkg.go.dev/github.com/bpradana/utgard"><img src="https://pkg.go.dev/badge/github.com/bpradana/utgard.svg" alt="Go reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-0b0d12.svg" alt="MIT license"></a>
</p>

<p align="center">
  <a href="docs/getting-started.md"><b>Get started</b></a> ·
  <a href="docs/how-it-works.md">How it works</a> ·
  <a href="docs/README.md">All guides</a> ·
  <a href="https://pkg.go.dev/github.com/bpradana/utgard">Go reference</a>
</p>

---

Someone finds a way into your API and starts looking around. They try `/api/admin/settings`. It answers. One setting contains an API key. They try the key…

…and your phone buzzes, because **that route was never real, and neither was the key.**

Utgard adds fake routes like this to your Go service. Your users never see them, because nothing links to them. Anyone who finds one was looking for it.

## See it happen

```mermaid
sequenceDiagram
    actor V as Visitor
    participant U as Utgard
    participant A as Your app
    participant Y as You
    V->>U: GET /api/admin/services
    U-->>V: 401 unauthorized
    V->>U: GET /api/admin/settings/11c8fe73…
    U-->>V: 200 { …, "api_key": "xgr_live_1KU2G3…" }
    V->>U: GET /api/admin/services, with that key
    U-->>V: 200, more fictional records
    U->>Y: 🔴 Someone used a decoy key
    V->>U: GET /orders, with that key
    U->>A: passed on, unchanged
    A-->>V: 401 from your own sign-in
    U->>Y: 🔴 The same key, now on a real route
```

A locked door, a key left on the table, and a bell on the door. Only someone who took the key from a decoy can ring that bell.

## Try it in one minute

You need Go 1.25 or later. This plays the whole story on your own machine:

```sh
git clone https://github.com/bpradana/utgard
cd utgard
GOWORK=off go run ./examples/nethttp
```

```text
1. GET /api/admin/services without a key: 401
2. GET /api/admin/settings: 200, a setting shows an api_key
3. GET /api/admin/services with that key: 200
   CRITICAL decoy_key_used: key from decoy 1 used on decoy 2 by 127.0.0.1, status 200
4. GET /orders with that key: 401 from the real application
   CRITICAL decoy_key_used: key from decoy 1 used on a real route by 127.0.0.1
5. GET /orders with a real token: 200 from the real application
```

## Add it to your service

```sh
go get github.com/bpradana/utgard@v1.0.0-rc.1
```

Choose paths that your service does not use, and wrap your handler:

```go
package main

import (
	"context"
	"encoding/hex"
	"log"
	"net/http"
	"os"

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
		Observer: utgard.ObserverFunc(func(_ context.Context, event utgard.Event) {
			if event.Critical {
				log.Printf("%s used a decoy key", event.Client)
			}
		}),
	})
	if err != nil {
		log.Fatal(err)
	}

	app := http.NewServeMux() // Your application.
	app.HandleFunc("GET /hello", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	log.Fatal(http.ListenAndServe("127.0.0.1:8081", engine.Middleware(app)))
}
```

Start it with `UTGARD_SECRET="$(openssl rand -hex 32)" go run .`, and then walk through it with the [getting started guide](docs/getting-started.md).

Using a framework? There is an adapter for [Gin](adapters/gin/README.md), [Echo](adapters/echo/README.md), [Chi](adapters/chi/README.md), and Fiber [v2](adapters/fiberv2/README.md) and [v3](adapters/fiberv3/README.md).

## Why you can put it in front of real traffic

- **Your app comes first.** Utgard answers only the paths you list. Every other request reaches your app once and unchanged, unless you turn on blocking.
- **It fails quietly.** If Utgard breaks inside, your app still works. Slow alerts and a dead Redis never hold up a request.
- **Fake keys open nothing real.** Your own sign-in still decides, and it has never heard of them.
- **It adds almost no work.** With `net/http` and Chi, a request without credentials costs about 40 nanoseconds and no memory. The core has one dependency.
- **It watches decoys, not people.** Events never contain bodies, queries or keys.

## Make it look like home

The best decoy looks like the route next to it. Save a few real responses, and `utgard learn` copies their *shape*: envelope, field style, ID format, headers and error pages. It does not keep their values.

```sh
utgard learn list.http missing.http > profile.json
```

[Match your API →](docs/matching-your-api.md)

## Get the alert where you work

| | |
|---|---|
| **Chat** | [Telegram](integrations/telegram/README.md), or any service through [one small interface](docs/alerts.md#send-alerts-somewhere-else) |
| **Metrics** | [Prometheus](integrations/prometheus/README.md) · [OpenTelemetry](integrations/otel/README.md) |
| **Logs** | [Zap](integrations/zap/README.md) · [Zerolog](integrations/zerolog/README.md) |
| **Several replicas** | [Redis](integrations/redis/README.md) |

Two experimental extras can change at any time: [orgsim](experimental/orgsim/README.md) invents a whole company for your decoys, and [arcade](experimental/arcade/README.md) makes visitors win a puzzle before they get a fake key.

## What it is not

Utgard is an alarm, not a lock. Keep your sign-in, permissions and rate limits. It sees only visitors who touch a decoy, so silence does not prove that nobody is there. A visit alone can be a scanner or a curious colleague. A *used key* deserves your attention right away.

**Status:** v1 is a release candidate. It has not had an outside security review yet. Start by only observing, and turn on [blocking](docs/blocking.md) when you trust what you see.

## Why "Utgard"?

In Norse myth, Thor once visited **Utgard**, the castle of a giant king. The king offered him some easy contests. Empty this drinking horn. Lift my cat. Wrestle my old nurse. The strongest of the gods failed at all three.

The next morning the king told him the truth. The horn was connected to the sea. The cat was the serpent that circles the world. The old woman was Old Age, and nobody beats her. Thor raised his hammer, but the castle was gone. There was only an empty plain.

That is this library: a place that looks real and keeps a visitor busy with things that are not what they seem, while you watch. The name means roughly "outer yard", the land outside the fence, and that is where your decoys stand. The logo tells the same story: a U with one solid wall, and one that is only an illusion.

## Learn more

| I want to… | Read |
|---|---|
| see my first alert | [Getting started](docs/getting-started.md) |
| understand the idea | [How it works](docs/how-it-works.md) |
| choose good paths | [Choosing decoys](docs/choosing-decoys.md) |
| know what an alert means, and what to do | [Signals and alerts](docs/alerts.md) |
| go live | [Going to production](docs/production.md) |
| upgrade from v0.2.0 | [Migration](docs/migration-v1.md) |

Found a problem? [Report security issues privately](SECURITY.md). Want to help? [Contribute](CONTRIBUTING.md).

[MIT license](LICENSE) · [Changes](CHANGELOG.md)
