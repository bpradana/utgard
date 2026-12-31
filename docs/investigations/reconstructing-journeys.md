# Reconstruct a path from recorded steps

A visitor opens a conversation, selects messages, then returns to the original tab and selects next. In arrival order you see three requests.

| Step | Parent | Edge | Resource | Depth |
|---|---|---|---|---|
| A | empty | empty | conversations | 0 |
| B | A | messages | messages | 1 |
| C | A | next | conversations | 1 |

The letters stand in for opaque step IDs. Both B and C came from A. Drawing a line from B to C would invent a click.

Group `Investigation.Journeys` by journey ID. Match each `Parent` to an earlier `Step`. Replaying a link can repeat a step. Compare `EntityRef` to find repeat visits to the same entity across paths. `Gaps` records time between arrivals and `Duration` spans the first and last retained steps.

A missing parent can mean older records expired or someone received a link from another client. Check `MissingParents`. Events without a journey, such as invalid links, remain in `Investigation.Activity`.

[Compare time windows](replay-and-comparison.md)
