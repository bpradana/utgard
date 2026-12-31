# Follow your first conversation

You'll open a fictional conversation, read a message and check that the two records agree. All you need is a checkout, Go 1.25 or later, and a browser.

## Start the demo

Run this from the repository root in a POSIX shell. Leave the terminal open. The observer prints a JSON line for each matched request and separate local notifications. No external messaging account is required.

```sh
GOWORK=off go run ./cmd/utgard serve --scenario messaging --observe
```

Open [http://127.0.0.1:9080/api/admin](http://127.0.0.1:9080/api/admin). The path is a decoy. The demo deliberately serves fictional conversations there.

1. Find `id` in the conversation. Remember the last few characters.
2. Select **messages**. Compare `conversation_id` with the ID you just saw. The sender's `employee_id` should also appear in the conversation's `participants`.
3. Select **parent**. The original conversation returns.
4. Choose **next**. The ID changes. Refresh this page and check that the new ID stays the same.

You've followed a **journey**, a sequence of visits connected by links. Refresh the entry from the same client within 15 minutes to reuse its journey. Following a link does not extend that interval. Links expire 24 hours after discovery by default and can disappear sooner if the local store restarts or evicts them.

## Observe two clients

In another terminal with curl and jq, run these commands while the observed server is running.

```sh
base=http://127.0.0.1:9080
entry=$(curl -fsS -H 'X-Demo-Client: alice' "$base/api/admin")
link=$(printf '%s' "$entry" | jq -er '.links.messages')
for visitor in alice alice bob; do
  curl -fsS -H "X-Demo-Client: $visitor" "$base$link" >/dev/null
done
```

Look for four `event` lines. The following table shows the matching notifications with aliases for the opaque client references. Delivery is asynchronous.

| Visitor | Event | Depth | Alert |
|---|---|---:|---|
| Alice | discovery | 0 | first_touch |
| Alice | exploration | 1 | first_exploration |
| Alice | exploration | 1 | Suppressed repeat |
| Bob | exploration | 1 | first_exploration |

The first follow produces lines like these, abbreviated for clarity.

```json
{"msg":"event","kind":"exploration","status":200,"client":"c1","journey":"j1","edge":"messages","depth":1}
{"msg":"alert","kind":"exploration","signal":"first_exploration","severity":"warning","client":"c1","journey":"j1","depth":1}
```

Compare `journey` across the four events. Match the message's `parent` to the conversation's `step` and look for the `messages` edge. Bob followed a shared link. His own history will lack the parent. Use `client` to distinguish visitors and `behavior` to check measurement quality. A `delivery` line explains a cooldown or other suppression. An alert can fire independently of the event's list of newly crossed thresholds.

For a separate milestone check, open the original entry and follow **next** ten times, each time using the latest response. Check the event depth after each click. Expect `sustained_exploration` at depth 3 and `deep_exploration` at depth 10. If you already tried this journey, restart the demo and open a fresh entry to clear cooldowns. If you see `standard_limited`, the console has reached its ten standard deliveries for the minute. Events still appear. Wait for the next minute and try a fresh journey. Only successful GET continuations qualify for the first follow notification. HEAD and rejected entry methods except OPTIONS can produce discovery alerts. See [delivery limits](operations/alerting.md) before repeating the exercise.

Only the loopback CLI with `--observe` accepts the two demo labels. Other values fall back to peer identity. By default browsers and curl on the same host can share an identity. A label cannot prove who is behind a request. Never trust this header in a deployed service. Use [verified identities](guides/client-identity.md).

In an embedded service, [investigate](investigations.md) using the live observer's full `ClientID`.

## Check what else the server handles

In another terminal, try these requests.

```sh
base=http://127.0.0.1:9080
curl -i "$base/api/admin"
curl -I "$base/api/admin"
curl -i -X POST "$base/api/admin"
curl -i "$base/api/v0/resources/bad"
curl -i "$base/health"
```

Expect JSON with status 200, a 200 with no body, a 405 allowing GET and HEAD, then two 404s. The first 404 comes from an invalid link. The demo has no health handler, which explains the second.

Stop the server with Ctrl-C. To inspect a single record offline, use `GOWORK=off go run ./cmd/utgard preview --scenario messaging --seed demo`. Preview links belong to that run.

**Next** — [Run the Go example](integration.md) and see why its health check succeeds.

When finished, press Ctrl-C to drain queued alerts. In-memory history disappears on exit.
