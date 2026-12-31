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

func TestStorageFailures(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	logger := subject.New(zerolog.New(&buf).Level(zerolog.ErrorLevel))

	for _, kind := range []string{"link_store_failed", "token_store_failed", "history_failed"} {
		buf.Reset()
		logger.Observe(t.Context(), hp.Event{Kind: kind})

		if !strings.Contains(buf.String(), kind) {
			t.Fatal(kind)
		}
	}
}
