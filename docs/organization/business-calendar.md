# Understand dates in a record

A journey captures an observation time when it starts. Follow an old link and you see the record as of that journey. Start a new one and time can advance.

Compare the same seeded preview at two dates.

```sh
utgard preview --scenario invoicing --seed demo --at 2026-01-01
utgard preview --scenario invoicing --seed demo --at 2027-01-01
```

Compare the invoice ID and creation date. Historical facts should stay stable. An older invoice may already have reached its final state. Use **recent** on time-based records to explore newer activity and **previous_day** to go back. Persistent entities such as employees retain their identities across days.

The calendar chooses base times in the company's timezone and emits UTC timestamps. Sunday is 0 and Saturday is 6. The end hour is exclusive. Use up to 366 holiday dates. Related activities can finish outside business hours. An order precedes its invoice, and a failed build blocks its rollout.

`WithReferenceTime` freezes synthetic time. `WithClock` supplies the observation clock. Link expiration still uses real time. Seeded previews default to January 1, 2026 UTC. Allow at least one complete local workday plus three hours between establishment and observation. For young organizations, pin the reference time across replicas and restarts. Generated history is limited to the available dates and can shift as that range grows.

[Configure a calendar](profiles.md) · [Check chronology](../scenarios/testing.md)
