# First journey

Run these commands from the Utgard repository root in a POSIX shell with Go, curl and jq. If another preview is using port 9080, stop it first. The core and local preview need Go 1.25 or later. For all adapters, follow [the workspace setup](../CONTRIBUTING.md).

## Inspect a response without a listener

```sh
GOWORK=off go run ./cmd/utgard preview --scenario messaging --seed demo
GOWORK=off go run ./cmd/utgard graph --scenario messaging
```

The first command prints a JSON object. The second prints Mermaid source for the relationships declared in the scenario. The runtime adds pagination and may add a link to another pack.

| JSON field | What to check |
|---|---|
| scenario | The selected pack, here messaging |
| resource | The entry resource, here conversations |
| page | Starts at zero |
| fields | Generated string values scoped to one journey, resource and page |
| links | Root-relative paths that the same server can resolve |

A seed makes local output repeatable. Preview links use a different key from a running server. To follow a link, obtain it from that server.

## Follow a live link

In one terminal run the following command.

```sh
GOWORK=off go run ./cmd/utgard serve --scenario messaging
```

In another terminal use curl and jq. The guard limits the second request to the local continuation namespace.

```sh
(
set -eu
origin=http://127.0.0.1:9080
first=$(curl -fsS "$origin/api/admin")
printf '%s\n' "$first" | jq '{scenario,resource,page,fields}'
next=$(printf '%s\n' "$first" | jq -er '.links.next')
case "$next" in
  /api/v0/resources/?*) second=$(curl -fsS "$origin$next") ;;
  *) echo "Missing or unexpected next link" >&2; exit 1 ;;
esac
printf '%s\n' "$second" | jq -e 'select(.resource == "conversations" and .page == 1) | {resource,page,fields}'
)
```

Expect page 1 of conversations. To check stability, repeat the second curl inside the block with the same link. The generated fields should match. A fresh request to /api/admin starts a new journey. Restarting the preview replaces its ephemeral key, so old links return 404. Keep the server running for the next checks.

## Check the boundary

```sh
curl -I http://127.0.0.1:9080/api/admin
curl -i http://127.0.0.1:9080/api/v0/resources/invalid
curl -i http://127.0.0.1:9080/health
```

Expect a successful HEAD without a body and two 404 responses. The standalone server has no health endpoint. In the [net/http example](../examples/nethttp/main.go), the host application owns /health and returns 204.

Stop the server with Ctrl-C in the first terminal.

Next, [mount the engine](integration.md) or [author a scenario](scenarios.md).
