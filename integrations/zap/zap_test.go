package zap

import (
	"testing"

	hp "github.com/bpradana/utgard"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestLog(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	New(zap.New(core)).Observe(t.Context(), hp.Event{Kind: "deep_exploration"})

	if logs.Len() != 1 || logs.All()[0].Level != zap.WarnLevel || logs.All()[0].ContextMap()["event"] != "deep_exploration" {
		t.Fatal("log fields")
	}
}
