# Troubleshooting

| Symptom | First check | Recovery |
|---|---|---|
| Module lookup goes to GitHub during local development | Run `go env GOWORK` from the failing directory | Use the correct workspace and local version replacement in [development setup](../CONTRIBUTING.md) |
| Only the core tests ran | Look for the five adapter package names | Run `mise run test` from the repository root |
| A discovery path returns 401 | Check middleware order and whether the gateway forwards the route | Mount the adapter ahead of authentication on reserved paths and retry in staging |
| Entry works but next returns 404 | Check for a prefix rewrite, changed key, expired link or mixed pack revisions | Obtain a fresh entry and compare the responding replicas |
| A custom scenario never appears | Check --dir and --scenario or the explicit WithScenarios selection | Use a unique name and add it to the selection |
| Validation fails on an unrelated file | The loader reads every supported file in the tree | Point the loader at a dedicated scenario directory |
| Responses return 429 | Compare rate_limited with host resource use | Investigate traffic volume and concurrency before increasing capacity |
| Responses return 503 | Check the selected renderer and the largest field values | Reduce output or adjust the byte limit after measuring cost |
| Alerts rise after rotation | Compare expired and invalid_reference events | Verify that all replicas accept the same previous secret during the transition |
| Metrics are missing | Check observer wiring, registration errors and the registry used by the scrape endpoint | Use one registered observer for that registry and generate a local discovery event |

## Command not found

If your shell cannot find `utgard` after `go install`, run `go env GOBIN`. Add the printed directory to your shell’s PATH. If the result is empty, run `go env GOPATH` and use the `bin` folder inside the first directory shown. For example, a GOPATH of `/home/sam/go` gives `/home/sam/go/bin`.

Open a new terminal and run `utgard version`. If you used `mise run build`, the binary lives in the checkout. Run `./bin/utgard version` there, or use `mise run install-cli` to install it.

## Rollback

Remove the adapter or disable it in the embedding service, then redeploy. Check an existing authenticated request and confirm discovery paths have reverted to their former behavior. No session tables or database migrations need cleanup. Keep raw links and secrets out of incident reports.
