# Find a built-in scenario

Run `utgard preview --scenario messaging --seed demo`, replacing `messaging` with a name below. The entry is the first resource you see.

| Scenario | Entry | Other resources |
|---|---|---|
| analytics | datasets | reports, dimensions |
| archive | archives | snapshots, manifests |
| backups | backups | — |
| billing | subscriptions | plans, cycles |
| collaboration | workspaces | boards, tasks |
| configuration | configuration | — |
| crm | leads | accounts, opportunities |
| deployments | environments | rollouts, revisions |
| devices | devices | sensors, readings |
| documents | folders | documents, revisions |
| email | inboxes | threads, drafts |
| esignature | envelopes | signers, signatures |
| exports | exports | jobs, files |
| fulfillment | orders | parcels, deliveries |
| hr | employees | reviews, benefits |
| infrastructure | services | instances, regions |
| inventory | depots | stocks, batches |
| invoicing | invoices | items, receipts |
| knowledge | categories | articles, revisions |
| marketplace | shops | products, orders |
| messaging | conversations | messages, attachments |
| notifications | topics | subscriptions, deliveries |
| observability | dashboards | monitors, alerts |
| organizations | companies | departments, teams |
| pipelines | builds | stages, artifacts |
| projects | projects | milestones, issues |
| reconciliation | statements | entries, matches |
| registry | packages | versions, releases |
| reporting | reports | schedules, runs |
| shipments | shipments | parcels, tracking |
| support | queues | tickets, replies |
| warehouses | warehouses | aisles, bins |

## Select a preset

| Preset | Selected scenarios in order |
|---|---|
| minimal | organizations |
| enterprise | organizations, hr, crm, documents, messaging |
| commerce | marketplace, inventory, fulfillment, billing |
| platform | infrastructure, projects, pipelines, registry, deployments, observability |
| all | Every loaded scenario, alphabetically, including custom ones |

The library starts with minimal. The CLI starts with all. Standard [route bindings](../guides/choosing-routes.md) can enable additional scenarios. `list` shows the selection, while `audit` counts enabled scenarios. A [business profile](../organization/profiles.md) changes the company behind those records.
