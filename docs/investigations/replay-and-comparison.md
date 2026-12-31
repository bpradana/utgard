# Compare the last two quarters of an hour

Did a burst just start? Read retained activity once and compare two adjacent windows ending at the same observation time.

```go
package investigation

import (
	"context"
	"fmt"
	"time"

	"github.com/bpradana/utgard"
)

func CompareTraffic(ctx context.Context, e *utgard.Engine, id string, at time.Time) error {
	rows, err := e.ClientHistory(ctx, id, 0)
	if err != nil {
		return err
	}
	before, now := e.Compare(id, rows, at)
	fmt.Println(before.Requests, now.Requests)
	earlier := e.Replay(id, rows, at.Add(-15*time.Minute))
	fmt.Println(len(earlier.Journeys))
	return nil
}
```

Call with `time.Now()` for a live comparison. Replay sorts a copy of the records and ignores activity after the cutoff. Its journeys include retained steps up to that point. Its summary covers only the preceding 15 minutes.

Replay never sends requests or runs response policies. It cannot recover discarded rows. Check the earliest retained timestamp before interpreting a zero in the earlier window.

[How retention works](history-and-retention.md)
