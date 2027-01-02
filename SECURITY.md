# Security

## Report a vulnerability privately

Use **Report a vulnerability** on the [repository Security tab](https://github.com/bpradana/utgard/security). If private reporting is unavailable, ask the owner for a private channel before sharing details. Keep vulnerability details out of public issues.

Include the affected revision, expected behavior, observed impact and a minimal local example using fictional data. Remove secrets, links, credentials and visitor information.

## Which versions get fixes

Only the newest version. Modules under `experimental/` can change or disappear at any time.

v1 is a release candidate. It has **not** had an outside security review yet, and has not been tested against a real Redis server or on other processors than those of our CI and an Apple M1. The [release check](docs/release-check.md) lists what was tested.

## What Utgard is, and is not

Utgard is an alarm. It does not replace sign-in, permissions, rate limits, a firewall or a full intrusion detection system.

| It sees | It does not see |
|---|---|
| Requests to decoy paths | Visitors who never touch a decoy |
| Its own decoy keys, on any path, in the [usual places](docs/faq.md#questions) | Stolen *real* keys |
| | Bodies, cookies, and traffic that does not pass the middleware |

**Who trusts whom:** your app does not trust Utgard with any permission, and Utgard trusts your app. Your `Identify`, `Source`, `Observer`, `Decide` and traps run with the same rights as the rest of your code.

## What is in the data

| Goes to | Contains |
|---|---|
| Events, logs | Time, method, status, client reference, decoy, and the origin of a key. Never a key, path, body or query. |
| Metrics | Decoy numbers, statuses and signals. No client. |
| Redis | Hashes, decisions and key origins. No client address and no key. |
| Telegram, if you use it | The event, including the client reference |

The client reference is an IP address by default. That can be personal data.

## Protect real traffic

- Keep your own sign-in, permissions and rate limits. Utgard protects nothing by itself.
- Never give a permission to a decoy key. Your application should not know these keys at all.
- Treat the secret like a password. Whoever has it can recognize every decoy and every decoy key. [Change it](docs/production.md#change-the-secret) after a leak.
- Use only invented data in your own record sources.
- Trust a forwarded address only when your own proxy sets it. This matters most with `Decide`, which can [block clients](docs/blocking.md#get-identify-right).
- Protect logs and metrics. They contain client addresses or show which routes are decoys.

Go through [the steps to production](docs/production.md) before you enable Utgard for real traffic.
