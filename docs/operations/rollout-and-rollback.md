# Roll out one change at a time

Record the current behavior of health, protected, unknown and proposed decoy paths. Test on a local or staging instance before routing traffic.

1. Run [scenario checks](../scenarios/testing.md) with the deployment configuration.
2. Enable observation on a small group of instances. Keep routes and keys consistent. Share short links across [replicas](multiple-replicas.md).
3. Check GET and HEAD on an entry, follow a returned link, and try a malformed link and POST. Compare with [expected responses](../reference/http-behavior.md).
4. Repeat your baseline application requests. Confirm health, authentication and unknown routes still behave as expected.
5. Watch response latency, generation failures, limits, dropped history and alerts. Check known legitimate traffic before expanding coverage.

## Roll back

If legitimate traffic is affected by a decision, disable `WithOnHit` across instances first. Stored decisions can still exist until expiry. If a decoy shadows a real route, remove the binding and restore the original handler. To bypass Utgard completely, restore the previous router configuration on all replicas.

Retest the baseline and drain alert workers after stopping producers. Saved links may now fail or reach your normal 404 handler. Keep the previous configuration available while investigating.
