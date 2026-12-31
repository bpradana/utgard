# Frequently asked questions

## Does Utgard read my database?

Built-in generators use fictional data. Host-provided generators and callbacks are ordinary Go code. Review what they access before deploying them.

## Can a legitimate client trigger an alert?

Yes. An old bookmark, an inventory scanner or a coworker following a link can all reach a decoy. Review [signal evidence](investigations/behavioral-signals.md) before deciding how to respond.

## Will it block visitors automatically?

No. The default limits protect decoy generation. Your application can opt into [temporary responses](guides/active-responses.md). Continue to enforce your own access controls.

## Why do the links change when the record looks identical?

By default, the same client gets stable links at an entry for 15 minutes. New journeys, identity changes, eviction or restarting a local store can change them. Stateless links use fresh randomness on each response.

## Do I need the CLI, Redis or a bot?

The Go library works on its own. The CLI lets you inspect and test content locally. Redis helps replicas share observations. Notifications need a configured destination.

## Can I use my own API format?

Yes. [Choose your routes](guides/choosing-routes.md), [customize the response](guides/customizing-responses.md) and [define your own scenario](scenarios.md).

## Does a clean audit mean attacks will stop?

No. An audit checks generated records and relationships. It does not measure attacker behavior or the effectiveness of your application's defenses.

[Return to the handbook](README.md)
