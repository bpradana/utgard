# Read a notification

Start with the explanation, then check the evidence and the recommended action. Severity tells you what to review first. It never blocks a client.

## Example from a pagination walk

```text
🟠 High · Utgard — Systematic enumeration

The client followed pagination links to 5 previously unseen records in 4 minutes.

Client: 8f3a91bc
Scenario: invoicing
Resource: invoices
Journey: j_7f821a

Evidence
• 5 observed · threshold 5 within 15 minutes

Client activity over 15 minutes
• Journeys: 1
• Scenarios: 1
• Unique records: 6
• Maximum depth: 5

Recommended action
Review pagination in this client's history and compare it with real API access.

Service: Payments
Environment: Production
Timestamp: 2026-12-31 15:04 WIB
```

The starting invoice counts toward six records. Only the five pagination visits count toward enumeration. Four minutes elapsed between the first and last qualifying visits. Fifteen minutes is the detection window. The worker reports the crossing immediately.

## What each signal means

Examples use default thresholds. Client totals cover 15 minutes even when the trigger uses a shorter window. See [signal definitions](../investigations/behavioral-signals.md) for possible legitimate explanations.

| Signal | Priority | Example evidence | First check |
|---|---|---|---|
| first_touch | 🔵 Info | One entry attempt except OPTIONS | Known scanners and internal tools |
| first_exploration | 🟡 Warning | First successful GET continuation for this client and journey | Match the parent step and check the destination |
| broad_discovery | 🟡 Warning | Three entry routes within five minutes | Inventory scan schedule |
| repeated_discovery | 🟡 Warning | Five entry attempts within five minutes | Retry timing |
| sustained_exploration | 🟡 Warning | Depth three | First links followed |
| repeated_traversal | 🟡 Warning | Three visits to previously seen records | Backtracking or repeated requests |
| invalid_references | 🟡 Warning | Five invalid links in one minute | Key and route changes |
| cross_scenario | 🟠 High | Three scenarios visited | Transitions between business areas |
| focused_exploration | 🟠 High | Five distinct records in one scenario | Which records interested the visitor |
| systematic_enumeration | 🟠 High | Five next links to new records | Pagination on real endpoints |
| deep_exploration | 🟠 High | Journey depth ten | Deepest branch of that journey |
| budget_pressure | 🟠 High | Five admission failures in one minute | Limit type and shared identities |
| honeytoken_used | 🔴 Critical | One synthetic credential submitted | Issuing journey |
| cross_client_credential | 🔴 Critical | Issuer and submitter references differ | Both histories and recent identity changes |

Discovery, first exploration and deep alerts use their own [notification rules](../operations/alerting.md). A deep alert reports the triggering journey's depth and configured alert threshold. Operational traffic summaries default to Warning. Budget summaries, rendering failures and link storage failures default to High.

## When a credential changes hands

A single submission produces one credential notification. Here is the identity section of a cross-client message.

```text
🔴 Critical · Utgard — Cross-client credential use

A synthetic credential issued to one client was submitted by another.

Issued to: 8f3a91bc
Submitted by: 72db19ef
Origin: configuration
Journey: j_7f821a
```

The journey belongs to the credential's origin. The activity summary describes the submitting client. If cross-client notifications are filtered out, an enabled honeytoken notification can still fire. Other signals from the same request remain independent.

Use the first eight characters as a search hint. Confirm the full reference in trusted local observations before acting. A rotation can change references. Missing measurements are omitted or flagged. Truncated history means some steps may no longer be available for replay.

[Investigate a client](../investigations.md) · [Configure delivery](../operations/alerting.md)
