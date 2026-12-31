# Security

## Report a vulnerability privately

Use **Report a vulnerability** on the [repository Security tab](https://github.com/bpradana/utgard/security). If private reporting is unavailable, ask the owner for a private channel before sharing details. Keep vulnerability details out of public issues.

Include the affected revision, expected behavior, observed impact and a minimal local example using fictional data. Remove secrets, links, credentials and visitor information.

## Protect real traffic

Keep authorization, authentication and perimeter limits in place. Reserve unused paths and review trusted scenario files and Go extensions. Use dedicated random secrets, fictional company data and only email domains you own or the default invalid domain.

Use opaque client IDs. Treat forwarded headers as untrusted unless your own proxy verifies them. Protect logs and investigation records. Honeytoken checks and temporary decisions can affect every request covered by middleware. Never grant permissions to a synthetic credential.

[Review the deployment checklist](docs/production.md) before enabling a service.
