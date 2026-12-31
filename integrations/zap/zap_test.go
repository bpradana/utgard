package zap_test

import (
	"testing"

	subject "github.com/bpradana/utgard/integrations/zap"

	hp "github.com/bpradana/utgard"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestLog(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zap.DebugLevel)
	subject.New(zap.New(core)).Observe(
		t.Context(),
		hp.Event{Kind: "deep_exploration", ClientID: "private", ClientRef: "opaque"},
	)

	if fields := logs.All()[0].ContextMap(); fields["client_ref"] != "opaque" || fields["client_id"] != nil {
		t.Fatal(fields)
	}

	if logs.Len() != 1 ||
		logs.All()[0].Level != zap.WarnLevel ||
		logs.All()[0].ContextMap()["event"] != "deep_exploration" {
		t.Fatal("log fields")
	}
}

func TestStorageFailures(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zap.ErrorLevel)
	logger := subject.New(zap.New(core))

	for _, kind := range []string{"link_store_failed", "token_store_failed", "history_failed"} {
		logger.Observe(t.Context(), hp.Event{Kind: kind})

		if len(logs.TakeAll()) != 1 {
			t.Fatal(kind)
		}
	}
}
