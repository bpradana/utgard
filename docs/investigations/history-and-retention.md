# Why a summary can show more visits than history

If one client makes 100 requests in a minute, the rolling summary can count 100 while the default history retains only the latest 64. These serve different purposes.

- `ClientHistory(ctx, id, limit)` returns the newest retained rows in chronological order. Zero requests all available rows.
- `ClientSummary(ctx, id)` reads independent rolling measurements over 15 minutes. Shorter windows apply to some [signals](behavioral-signals.md).
- `Investigate` combines the two. `HistoryTruncated` indicates that recent counts exceed available rows. `Incomplete` warns about partial measurements, including overflow of the 512 distinct tracking keys per client or storage errors.

Local history retains up to 10,000 clients, 64 rows each, 100,000 rows total and 24 hours of activity. Capacity can evict records earlier. To retain more detail per client, pass `utgard.WithHistoryLimits(utgard.HistoryLimits{PerClient: 256})`. Zero fields keep defaults.

Records omit raw requests, user agents and credentials. They still describe behavior. Restrict who can query them. Local state disappears on restart. Utgard writes no history files.

Use [Redis](../integrations/redis.md) or a host implementation of `InvestigationStore` for shared history. Implement `WindowStore` too for shared counters. On errors, local fallback can leave gaps. Monitor `history_failed` and `history_dropped`.
