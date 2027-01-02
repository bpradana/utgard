# arcade

`arcade` is an optional trap for [Utgard](../../README.md). It offers a falling-block puzzle as the way to get an access key. Playing costs a visitor time. The key is a decoy key, so using it raises a critical alert.

**Experimental.** This module stays at v0. Any release can change or remove it. Utgard works without it.

```go
game, err := arcade.New(arcade.Config{Path: "/api/internal/access", Decoy: 1})
if err != nil {
	log.Fatal(err)
}

engine, err := utgard.New(utgard.Config{
	Secret: secret,
	// The decoy requires its own key, and only the puzzle gives it away.
	Decoys: []utgard.Decoy{{Path: "/api/internal/exports", Kind: "settings", ID: 1, Requires: 1}},
	Traps:  []utgard.Trap{game},
})
```

[examples/arcade](examples/arcade) plays a whole game on a local server and prints the alert. Start it in this directory with `go run ./examples/arcade`. It takes about 4 seconds.

## Where to mount it

Nothing is mounted until you add the trap. Use only a path that nobody has a reason to visit. Never use a real sign-in page, and never put it in front of real users.

## Modes

| Mode | Result |
|---|---|
| `arcade.Long` (default) | 40 lines give the key. A used key is the strongest signal that Utgard has. |
| `arcade.Endless` | After every 40 lines, 40 more are needed. There is never a key, so the only signal is that someone plays. |

## Requests

| Request | Answer |
|---|---|
| `GET {path}` | Instructions |
| `POST {path}/sessions` | 201 with a board and a session |
| `POST {path}/moves` with `{"session": "…", "moves": ["left", "drop"]}` | 200 with the new board and a new session, or the key |

The moves are `left`, `right`, `rotate`, `down` and `drop`, with 1 to 64 in one request.

## What it reports

- `trap_started` once for each session, and `trap_won` for each winning answer.
- `Arcade.Stats()` counts sessions, moves and wins. Moves are not events.
- `decoy_key_used`, which is critical, when a visitor sends the key.

## Limits

- The server stores no game. The board is in the session token, encrypted with AES-256-GCM. A token is valid for 2 hours and works on every replica.
- A visitor can send an old token again and go back in a game. That is accepted, because the prize is only a decoy key.
- Request bodies are limited to 4 KB, and a client to 5 requests in a second on each replica. Clients are told apart by `Config.Identify`. Set a read timeout on your server as well.
- After you change the secret, open games end.
- A program wins within seconds. The puzzle slows down only visitors that think about each move, and nothing here shows that a particular tool will play.
