# Where does a link take you?

Try `utgard serve --dir examples/museum --scenario museum` from the checkout. Open [collections](http://127.0.0.1:9080/api/admin) and choose **next** before exploring. Starting on the second record makes the difference visible.

| From the second collection | Expected destination |
|---|---|
| browse → history → item | The same second object you saw under browse |
| browse → collection | The second collection |
| directory → catalog | The first collection |

In the [museum file](../../examples/museum/museum.yaml), resources have no shared entity. A `many` link preserves the current index. A `one` link starts at index zero. Each link returns a single record.

## Give a parent several children

For entity-backed resources Utgard uses the entity mapping, even for a `one` relation. Messaging declares `groups: {messaging_conversations: 5}` on messages. Conversation index 1 opens message index 5. Messages 5 through 9 point back to conversation 1. See [shared identities](../organization/shared-identities.md).

## Connect scenarios

`relations` names local resources. `related` lists qualified destinations such as `hr.employees`. All destinations must exist in the catalog. Only enabled destinations appear. The first eligible destination normally gets the `related` link. Others appear under qualified names. [Adaptation](../guides/adaptive-behavior.md) can change which one comes first.

Utgard supplies `next` while another record is available. A finite employee or team list can end without it. Time-based entities can offer `recent` and `previous_day`. Leave these labels and `related` out of local relations.

[Check your graph](testing.md)
