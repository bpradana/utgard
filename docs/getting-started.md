# Follow your first conversation

You'll open a fictional conversation, read a message and check that the two records agree. All you need is a checkout, Go 1.25 or later, and a browser.

## Start the demo

Run this from the repository root in a POSIX shell. Leave the terminal open. A quiet terminal is normal.

```sh
GOWORK=off go run ./cmd/utgard serve --scenario messaging
```

Open [http://127.0.0.1:9080/api/admin](http://127.0.0.1:9080/api/admin). The path is a decoy. The demo deliberately serves fictional conversations there.

1. Find `id` in the conversation. Remember the last few characters.
2. Select **messages**. Compare `conversation_id` with the ID you just saw. The sender's `employee_id` should also appear in the conversation's `participants`.
3. Select **parent**. The original conversation returns.
4. Choose **next**. The ID changes. Refresh this page and check that the new ID stays the same.

You've followed a **journey**, a sequence of visits connected by links. A fresh visit to the entry path starts another journey, even when the first record looks familiar.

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
