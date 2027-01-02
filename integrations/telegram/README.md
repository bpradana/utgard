# Utgard for Telegram

Send Utgard alerts to a Telegram chat.

## Install

You need Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/telegram@v1.0.0-rc.1
```

Keep the version in the command, because Go does not pick a release candidate by itself.

## Example

```go
package monitoring

import (
	"github.com/bpradana/utgard/alerts"
	"github.com/bpradana/utgard/integrations/telegram"
)

func NewAlerts(token, chat string) (*alerts.Engine, error) {
	client, err := telegram.New(telegram.Config{BotToken: token, ChatID: chat})
	if err != nil {
		return nil, err
	}

	return alerts.New(alerts.Config{
		Notifiers:   []alerts.Notifier{client},
		Service:     "shop",
		Environment: "production",
	})
}
```

Set the result as `utgard.Config.Observer`. On shutdown, close the Utgard engine first and the alert engine after it.

A message looks like this:

```text
🔴 Critical · Utgard: Decoy key used

A client sent a key that only a decoy gives away.

Client: 192.0.2.7
Operation: 1.7.3
Request: GET on decoy 2 (services), status 200
Key from: decoy 1, record 3
```

**What leaves your service:** Telegram receives the client reference, by default an IP address. It never receives a key, a request path or a body. This can be personal data.

- **Credentials.** Load the bot token from your secret store, and never log the `Config`.
- **Look before you send.** `telegram.Format(alert)` returns the text without sending it.
- **Send a real one.** Call `client.Send` once with an `alerts.Alert` of your own. It returns an error when Telegram refuses it.
- **A missing message** is often a cooldown or a rate limit. [Where did my alert go?](../../docs/alerts.md#where-did-my-alert-go)

`Config` has one `Observer`. To use this together with other integrations, [combine them](../../docs/alerts.md#several-destinations).

[Utgard](../../README.md) · [MIT license](LICENSE)
