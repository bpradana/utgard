# Give your scenarios a shared company

Imagine opening a message and looking up its sender in HR. The name and employee ID should agree. Utgard generates both records from a shared identity.

Try `utgard organization --preset enterprise --profile logistics --seed demo --json`. The preset chooses scenarios. The profile supplies company defaults. Here you get enterprise routes with a logistics workforce.

```mermaid
graph LR
    Team --> Employee
    Employee --> Device
    Employee --> Message
    Conversation --> Message
    Project --> Repository --> Build --> Deployment
    Order --> Invoice --> Receipt
```

These are data relationships. The links a visitor can follow depend on the enabled scenarios.

1. [Choose a profile](organization/profiles.md) and supply fictional details.
2. [Share identities](organization/shared-identities.md) between records.
3. [Set working days](organization/business-calendar.md) and inspect older records.
4. [Audit the result](scenarios/testing.md).
