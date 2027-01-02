# Security

## Report a vulnerability privately

Use **Report a vulnerability** on the [repository Security tab](https://github.com/bpradana/utgard/security). If private reporting is unavailable, ask the owner for a private channel before sharing details. Keep vulnerability details out of public issues.

Include the affected revision, expected behavior, observed impact and a minimal local example using fictional data. Remove secrets, links, credentials and visitor information.

## Protect real traffic

- Keep your own sign-in, permissions and rate limits. Utgard is an alarm and protects nothing by itself.
- Never give a permission to a decoy key. Your application should not know these keys at all.
- Treat the secret like a password. Whoever has it can recognize every decoy and every decoy key.
- Use only invented data in your own record sources.
- Trust a forwarded address only when your own proxy sets it. This matters most with `Decide`, which can block clients.
- Protect logs and metrics. They contain client addresses and show which routes are decoys.

Go through the [production checklist](docs/production.md) before you enable Utgard for real traffic.
