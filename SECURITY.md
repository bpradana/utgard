# Security

## Report a vulnerability

For the GitHub repository, look for **Report a vulnerability** on the [Security tab](https://github.com/bpradana/utgard/security). If that private option is unavailable, ask the repository owner for a private channel before sending details. Do not post vulnerability details in public issues. Use synthetic test data and local instances. Do not include secrets or visitor data in reports.

## Deploy safely

Utgard only observes requests that reach its decoy routes. Keep real authentication, authorization and perimeter controls in place. Scenario files and Go extensions are trusted deployment inputs. Keep production data, URLs and credentials out of them. Use independent signing secrets. The engine never issues credentials for real services.
