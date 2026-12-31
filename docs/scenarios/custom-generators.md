# Generate a shelf code in Go

Suppose a shelf label always has a letter and two digits. Register a deterministic function before loading the catalog.

```go
package catalog

import (
	"fmt"
	"io/fs"

	"github.com/bpradana/utgard"
)

func New(secret string, files fs.FS) (*utgard.Engine, error) {
	return utgard.New(
		utgard.WithDefaultRoutes(), utgard.WithSecret(secret),
		utgard.WithGenerator("shelf", func(seed uint64) string {
			return fmt.Sprintf("%c%02d", 'A'+seed%26, seed/26%100)
		}),
		utgard.WithScenarioFS(files),
		utgard.WithScenarios("library"),
	)
}
```

Add `shelf: {generator: shelf}` to the library book fields. Pass a filesystem containing that file. Check that the same book keeps its code on refresh. Codes can repeat across books because there are only 2,600 combinations.

The stock CLI has no access to application functions and will reject `shelf`. Construct your own engine in a Go test and inspect `engine.Audit().Findings`.

Keep output bounded and calls concurrency-safe. Avoid network access, shared random state and reading the current time. Overriding built-in names can affect many scenarios at once.
