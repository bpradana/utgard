# Send an alert to Telegram

Use Go 1.26 and [workspace setup](../installation.md). Run `go work use ../utgard/integrations/telegram`. Supply a bot token and an authorized chat ID from your secret store.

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

Construction validates configuration locally. To inspect formatting offline, call `telegram.Format(alerts.Alert{Kind: "discovery"})`. Never log the config. Review [notification examples](../reference/notifications.md) before enabling delivery. Messages can include journey IDs, scenario and resource names, shortened client references and aggregate counts. They omit user agents, credential values, client IDs and request URLs.

For live delivery, [attach and start the worker](../operations/alerting.md). A successful discovery should produce a message subject to cooldowns and quotas. If it doesn't, check chat permissions, optional `ThreadID` and delivery metrics. The default timeout is five seconds per attempt with up to three attempts. Stop producers before closing the worker.
