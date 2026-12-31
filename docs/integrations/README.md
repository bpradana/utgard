# Connect existing tools

For a first visit, [standard Go logging](../observability.md) works without optional modules. Choose a recipe when you need more.

| Goal | Guide |
|---|---|
| Count visits and graph latency | [Prometheus](prometheus.md) |
| Connect requests to traces | [OpenTelemetry](opentelemetry.md) |
| Use your structured logger | [Zap](zap.md) or [Zerolog](zerolog.md) |
| Receive notifications | [Telegram](telegram.md) with [alert policies](../operations/alerting.md) |
| Share state across instances | [Redis](redis.md) |

These modules require Go 1.26. The examples use the [local application workspace](../installation.md) with the core version replacement. Add the module in your app directory and use each helper from startup code. The host owns external clients and their shutdown.
