# Troubleshoot Utgard

## Command not found

Run `GOWORK=off go run ./cmd/utgard version` from the checkout. If that works, check `go env GOBIN`. When it's empty, the usual installation directory is the first GOPATH entry's `bin` directory. Add the appropriate directory to your PATH and retry `utgard version`.

## The example won't start

- **Module lookup fails for v0.2.0.** Check `go env GOWORK`, `go list -m` and the [local replacement](installation.md). Optional modules require Go 1.26.
- **Invalid encryption key.** The application must pass the secret explicitly. Check its byte length without printing the value.
- **Address already in use.** Stop the previous demo. The CLI uses 9080, net/http uses 8080 and the framework examples use 8081.
- **Unknown field or duplicate scenario.** Point `--dir` at a dedicated scenario directory. Check `metadata.name` against the [built-ins](scenarios/built-in-scenarios.md).

## A request gives the wrong result

| Symptom | First check |
|---|---|
| Unexpected data at admin | Compare CLI and library [defaults](reference/defaults.md). Pick the same scenario explicitly. |
| Entry gets 401 | Check authentication order and active reauthentication decisions. |
| Real route gets 403 | Check temporary decisions and shared client IDs. |
| Entry gets 404 | Inspect `engine.Routes()` and gateway rewrites. |
| Link gets 404 | Get a new link from this server. Check expiry, eviction, shared link storage, keys, prefix and scenario revisions across replicas. |
| OPTIONS gets 405 | Reserved paths allow GET and HEAD. Review your preflight handling. |
| 429 | Inspect `BudgetReason` or a throttle decision. [Review limits](operations/resource-limits.md). |
| 503 | Check for `link_store_failed`. Compare serialized bytes to the response budget and inspect renderer errors. |
| Browser shows JSON | Check the first Accept value. Try `curl -H 'Accept: text/html' http://127.0.0.1:9080/api/admin`. |

## Nothing shows up in monitoring

The preview server has no event logger. Try the [logging example](integration.md). Zap and Zerolog use Debug for discovery. For notifications check [startup, suppression and delivery](operations/alerting.md). For incomplete paths check [history limits](investigations/history-and-retention.md).

If real traffic changed unexpectedly, [roll back](operations/rollout-and-rollback.md) and repeat the original request.

## A critical alert is missing

Check the configured severity override, allowed and disabled signals, and `filtered` and `cooldown` counts. Cross-client use normally replaces the ordinary token alert for that submission. Inspect `critical_event_drop`, `critical_notification_drop` and `critical_limited`. If none changed, check sender retries, notifier failures and shutdown deadlines. [Review delivery settings](operations/alerting.md#delivery-under-load).
