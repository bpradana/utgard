# Investigate a visit

Suppose your log shows a discovery followed by several requests for messages. Did someone read one thread twice, open five conversations, or return through a different entry?

Start with the opaque `ClientID` on the event. Use the same running engine that observed the requests or a replica sharing the investigation store. Keep this query in operator tooling.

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
