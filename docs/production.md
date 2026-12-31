# Deploy Utgard safely

Start with observation on one unused route. Make sure a visitor can explore fictional records without touching a real handler.

## Before the first request

- [Check ownership](guides/choosing-routes.md) of entries and the entire continuation prefix, including proxy rewrites, every method and routes with parameters.
- Use fictional data and a dedicated secret from your secret manager. Keep [keys consistent](operations/secret-rotation.md) across instances.
- Establish a [trusted client identity](guides/client-identity.md). Test a request through your proxy.
- Choose [resource limits](operations/resource-limits.md) that leave capacity for real traffic.
- Review application, proxy and tracing logs for full paths or credentials. Attach an [observer](observability.md) and test [alerts](operations/alerting.md).

## Before expanding traffic

Run the [rollout checklist](operations/rollout-and-rollback.md). For [multiple replicas](operations/multiple-replicas.md), test a link across instances and decide which state needs sharing.

Enable [adaptive navigation](guides/adaptive-behavior.md), [honeytokens](guides/honeytokens.md) and [active responses](guides/active-responses.md) separately. Measure unexpected matches among legitimate clients before considering enforcement. A decoy cannot replace authorization on real data.

[Diagnose failures](troubleshooting.md) · [Security reporting](../SECURITY.md)
