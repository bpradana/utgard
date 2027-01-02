# Utgard guides

New here? Read the first two pages in order. They take about ten minutes.

**Learn**

1. [Getting started](getting-started.md): from nothing to your first alert
2. [How it works](how-it-works.md): decoys, keys and signals in plain words
3. [Choosing decoys](choosing-decoys.md): which paths to use, and which to avoid

**Fit it into your app**

4. [Frameworks](frameworks.md): Gin, Echo, Chi, Fiber, and the order of middleware
5. [Matching your API](matching-your-api.md): make decoys look like the routes around them
6. [Your own records](custom-records.md): replace the built-in fictional data

**Run it**

7. [Signals and alerts](alerts.md): what each signal means, and what to do when it rings
8. [Going to production](production.md): four steps, replicas, secrets and trouble
9. [Blocking](blocking.md): slow down or refuse a client, and undo it

**Look it up**

- [Questions and problems](faq.md)
- [Configuration](configuration.md): every setting, default and [module version](configuration.md#modules-and-versions)
- [Performance](performance.md)
- [Go reference](https://pkg.go.dev/github.com/bpradana/utgard)
- Integrations: [Redis](../integrations/redis/README.md), [Prometheus](../integrations/prometheus/README.md), [OpenTelemetry](../integrations/otel/README.md), [Telegram](../integrations/telegram/README.md), [Zap](../integrations/zap/README.md), [Zerolog](../integrations/zerolog/README.md)
- [The `utgard` command](../cmd/utgard/README.md)

**Experimental,** can change at any time

- [orgsim](../experimental/orgsim/README.md): a whole invented company
- [arcade](../experimental/arcade/README.md): a puzzle in front of a fake key

<details>
<summary>Words we use</summary>

| Word | Meaning |
|---|---|
| Decoy | A fake route that you configured |
| Record | One piece of invented data that a decoy shows |
| Decoy key | A fake API key that Utgard recognizes |
| Signal | Behavior that stands out, such as `exploration` |
| Event | What your `Observer` receives: one request, or one signal |
| Alert | A message to people, made from an event |
| Trap | An optional route with its own behavior, such as a puzzle |
| Decision | Throttle or block a client, if you turn that on |
| Your app, or the host | The real service behind Utgard |

</details>

<details>
<summary>Project records, for maintainers</summary>

- [Contributing and releasing](../CONTRIBUTING.md)
- [Design decisions](decisions.md)
- [Release check of v1.0.0-rc.1](release-check.md)
- [Approved v1 API](api-v1.md)

</details>
