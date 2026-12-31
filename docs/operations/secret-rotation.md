# Rotate the link encryption key

Short links look up encrypted state. Local memory is lost on restart. For rolling upgrades, [share the link store](multiple-replicas.md) before issuing links. The alternative, `WithStatelessLinks(true)`, puts encrypted state in longer, randomized URLs and disables entry reuse. Switching modes invalidates existing links.

Each replica issues links with `WithSecret` and can read a second key supplied through `WithPreviousSecret`. Use independent secrets generated from at least 32 random bytes. The example names A and B stand for secret manager entries.

1. Start with A everywhere. To preserve live journeys during a rolling change, first deploy A as primary and B as the second key everywhere.
2. Switch the primary to B and keep A as the second key. Check that links from both generations work across instances.
3. Wait at least the longest configured journey lifetime after the last instance stops issuing A links. Remove A and verify a fresh journey.

For a compromised key, remove it immediately and accept that old links will fail. A previous key cannot recover legacy plaintext links, changed route prefixes or incompatible scenario revisions.

The primary secret also affects peer identities, token origin comparisons and default synthetic data. Plan for changed client references and possible cross-client signals. Set a stable [organization seed](../organization/shared-identities.md) before rotation if business identity continuity matters.
