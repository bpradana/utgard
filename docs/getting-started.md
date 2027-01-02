# Getting started

In ten minutes you will run a small service with two decoys, play the attacker, and see the alert.

You need Go 1.25 or later, `curl` and `openssl`.

## 1. Create a service

```sh
mkdir utgard-demo && cd utgard-demo
go mod init example.com/demo
go get github.com/bpradana/utgard@v1.0.0-rc.1
```

Save the [example from the README](../README.md#add-it-to-your-service) as `main.go`. It has one real route, `/hello`, and two decoys:

| Path | What it does |
|---|---|
| `/api/admin/settings` | Open to everyone. Each record shows a fake key. |
| `/api/admin/services` | Locked. Opens with a fake key from a setting. |

Start it:

```sh
UTGARD_SECRET="$(openssl rand -hex 32)" go run .
```

Leave it running and open a second terminal.

## 2. Check that the real app still works

```sh
curl -i http://127.0.0.1:8081/hello
```

You get the `204` of the real handler. Utgard passed the request on.

## 3. Play the attacker

**Try the locked door.**

```sh
curl http://127.0.0.1:8081/api/admin/services
```

```json
{"error":"unauthorized"}
```

**Look at the open one.**

```sh
curl "http://127.0.0.1:8081/api/admin/settings?page_size=1"
```

```json
{"data":[{"id":"11c8fe73-f788-4774-a3b1-01250ec5247d","name":"drivarias_zumealiar","enabled":false,…}],"page":1,"page_size":1,"total":11}
```

Your values are different. They all come from your secret, so no two deployments look the same.

**Open one record.** Put the `id` from your own response in the path:

```sh
curl http://127.0.0.1:8081/api/admin/settings/YOUR-ID
```

```json
{"id":"11c8fe73-…","name":"drivarias_zumealiar",…,"api_key":"xgr_live_1KU2G3zjtClQDDnOp0YenY"}
```

There is the bait. The list does not show it, just as a careful API would not.

**Take the bait.**

```sh
curl -H "Authorization: Bearer YOUR-KEY" http://127.0.0.1:8081/api/admin/services
```

The door opens. Now look at the first terminal:

```text
127.0.0.1 used a decoy key
```

That is the whole idea. Nobody can have that key unless a decoy gave it to them.

## 4. Use the key on the real route

```sh
curl -i -H "Authorization: Bearer YOUR-KEY" http://127.0.0.1:8081/hello
```

The real handler answers as always, and you get a second alert. Utgard notices its own keys on every path, and it never uses them to let anyone in.

## Next

- [How it works](how-it-works.md) explains what you just saw.
- [Choosing decoys](choosing-decoys.md) helps you pick paths for your own service.
- [Signals and alerts](alerts.md) gets this message out of the terminal and into your chat.
