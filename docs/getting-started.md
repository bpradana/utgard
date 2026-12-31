# Follow your first journey

[Install the CLI](../README.md#try-the-cli), then start a messaging demo.

```sh
utgard serve --scenario messaging
```

## Follow a live link

Open [the demo](http://127.0.0.1:9080/api/admin) in a browser. You should see a heading called **conversations**, a few generated fields and links below them.

1. Note the conversation ID.
2. Click **next**. The ID changes because you opened another conversation.
3. Refresh the page. The ID stays the same because you reused the same signed link.
4. Click **messages** to open a message from this scenario.

A **journey** begins when you open `/api/admin` and continues as you follow its links. Opening that address again starts a new journey. Restarting the demo invalidates previous links.

## Inspect the JSON

Keep the server running. In another terminal, request the same entry path with curl.

```sh
curl -fsS http://127.0.0.1:9080/api/admin
```

| Field | Expected value |
|---|---|
| `scenario` | `messaging` |
| `resource` | `conversations` |
| `page` | `0` at the start, `1` after following `next` |
| `fields` | Generated values such as the conversation ID |
| `links` | Paths on this server, including `messages` and `next` |

## Check the boundary

```sh
curl -I http://127.0.0.1:9080/api/admin
curl -i http://127.0.0.1:9080/api/v0/resources/invalid
curl -i http://127.0.0.1:9080/health
```

Expect a successful HEAD without a body and two 404 responses. The demo has no health endpoint. In the [Go example](../examples/nethttp/main.go), the application handles `/health` and returns 204.

Stop the server with Ctrl-C.

## Inspect a response without a listener

```sh
utgard preview --scenario messaging --seed demo
```

The seed lets you reproduce the same example data. To follow links, use a response from the running server. The preview signs its links with a different key.

Next, [add Utgard to your service](integration.md) or [build a scenario](scenarios.md).
