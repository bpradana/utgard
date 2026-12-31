# Utgard for Telegram

Send grouped Utgard alerts to an authorized Telegram chat through the alerts worker.

## Install

Use Go 1.26 or later. Run this in your application's module.

```sh
go get github.com/bpradana/utgard/integrations/telegram@v0.1.0
```

## Example

Supply a bot token and an authorized chat ID from your secret store.

```go
package monitoring

import (
	"github.com/bpradana/utgard/alerts"
	"github.com/bpradana/utgard/integrations/telegram"
)

func Notifications(token, chat string) (*alerts.Engine, error) {
	client, err := telegram.New(telegram.Config{BotToken: token, ChatID: chat})
	if err != nil {
		return nil, err
	}
	return alerts.New(alerts.Config{
		Service:     "catalog",
		Environment: "staging",
		Notifiers:   []alerts.Notifier{client},
	})
}
```

Construction validates configuration locally. To inspect formatting offline, call `telegram.Format(alerts.Alert{Kind: "discovery"})`. Never log the config. Review [notification examples](../../docs/reference/notifications.md) before enabling delivery. Messages can include journey IDs, scenario and resource names, shortened client references and aggregate counts. They omit user agents, credential values, client IDs and request URLs.

For live delivery, pass the worker to `utgard.WithObserver(worker)` and call `worker.Start()` before serving requests. On shutdown, drain requests and check the error from `worker.Close(ctx)` with a deadline. See [worker setup](../../docs/operations/alerting.md). A successful discovery should produce a message subject to cooldowns and quotas. If it doesn't, check chat permissions, optional `ThreadID` and delivery metrics. The default timeout is five seconds per attempt with up to three attempts. Stop producers before closing the worker.

[Utgard](../../README.md) · [Documentation](../../docs/README.md) · [MIT license](LICENSE)
