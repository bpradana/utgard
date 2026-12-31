package zerolog_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	subject "github.com/bpradana/utgard/integrations/zerolog"

	hp "github.com/bpradana/utgard"
	"github.com/rs/zerolog"
)

func TestLog(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	subject.New(zerolog.New(&buf)).Observe(
		t.Context(),
		hp.Event{Kind: "render_failed", UserAgent: "private", ClientID: "private", ClientRef: "opaque"},
	)

	if !strings.Contains(buf.String(), "opaque") ||
		strings.Contains(buf.String(), "private") ||
		!strings.Contains(buf.String(), `"level":"error"`) {
		t.Fatal(buf.String())
	}
}

func BenchmarkObserve(b *testing.B) {
	l := subject.New(zerolog.New(io.Discard))

	b.ReportAllocs()

	for b.Loop() {
		l.Observe(b.Context(), hp.Event{Kind: "discovery"})
	}
}
