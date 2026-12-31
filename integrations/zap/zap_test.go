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
