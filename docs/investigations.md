# Investigate a visit

Suppose your log shows a discovery followed by several requests for messages. Did someone read one thread twice, open five conversations, or return through a different entry?

Use the host’s opaque `ClientID` from a trusted application observer. Standard loggers expose `ClientRef`. Match a known host ID with `engine.ClientRef(id)` before querying history. Use the same running engine that observed the requests or a replica sharing the investigation store. Keep this query in operator tooling.

```go
package investigation

import (
	"context"
	"fmt"

	"github.com/bpradana/utgard"
)

func Inspect(ctx context.Context, engine *utgard.Engine, id string) error {
	report, err := engine.Investigate(ctx, id)
	if err != nil {
		return err
	}
	s := report.Summary
	fmt.Printf("%d visits across %d journeys, max depth %d\n",
		s.Requests, s.Journeys, s.MaximumDepth)
	for _, evidence := range s.Evidence {
		fmt.Println(evidence.Signal, evidence.Count, evidence.Threshold, evidence.Window)
	}
	for _, journey := range report.Journeys {
		fmt.Println(journey.ID, len(journey.Steps), journey.MissingParents)
	}
	return nil
}
```

Read the summary for recent activity, then inspect the retained steps for context. Counts can exceed the number of available steps. Check `HistoryTruncated`, `Incomplete` and errors before drawing conclusions.

- [Reconstruct a path](investigations/reconstructing-journeys.md) from a conversation and two branches.
- [Read the evidence](investigations/behavioral-signals.md) behind a signal.
- [Compare two periods](investigations/replay-and-comparison.md) without issuing requests.
- [Choose retention limits](investigations/history-and-retention.md) for your deployment.

## Start with a notification

Match its journey ID and timestamp to a local event. Compare the displayed client prefix with your observer's full `Event.ClientRef`. Use the verified local client ID for history queries. Short references can collide. A cross-client message identifies the issuing reference separately from the submitting reference. [Read the evidence](reference/notifications.md).

## Interpret counts and gaps

For identified visitors, Utgard timestamps activity at response completion. Live windows and replay use that same timestamp. `Requests` counts handled requests, including rejections. A credential match adds a separate `honeytoken_used` observation and increments `HoneytokenUses`. Its journey ID identifies where Utgard issued the credential. It adds no request or navigation step.

A successful HEAD request at an entry can signal discovery. HEAD requests contribute no delivered pages, navigation steps, exploration depth or learned link preferences. Journey steps include successful content requests. The activity list also retains attempts and failures.

Local and Redis history combine adjacent rate limits with the same method and budget reason in one UTC second. The combined row keeps the first timestamp. Read `Activity.Count` as the number of denials, with zero meaning one for individual and older rows. Summary counts and replay include every denial. Custom investigation stores can implement `LimitedHistoryStore` to enable this behavior. Redis uses optimistic transactions with bounded retries.

`HistoryTruncated` indicates that recent observations exceed retained history. `Incomplete` warns of missing measurements, including failed writes and tracking saturation. A replica keeps a local gap marker for the fifteen-minute window and shares it on its next successful window write for that visitor. Until then, another replica may have only partial evidence.
