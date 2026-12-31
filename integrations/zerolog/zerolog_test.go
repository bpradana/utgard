package zerolog

import (
	"bytes"
	"io"
	"strings"
	"testing"

	hp "github.com/bpradana/utgard"
	"github.com/rs/zerolog"
)

func TestLog(t *testing.T) {
	var buf bytes.Buffer
	New(zerolog.New(&buf)).Observe(t.Context(), hp.Event{Kind: "render_failed", UserAgent: "private", ClientID: "private", ClientRef: "opaque"})

	if !strings.Contains(buf.String(), "opaque") || strings.Contains(buf.String(), "private") || !strings.Contains(buf.String(), `"level":"error"`) {
		t.Fatal(buf.String())
	}
}

func BenchmarkObserve(b *testing.B) {
	l := New(zerolog.New(io.Discard))

	b.ReportAllocs()

	for b.Loop() {
		l.Observe(b.Context(), hp.Event{Kind: "discovery"})
	}
}
