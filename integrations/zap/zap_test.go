package zap_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/integrations/zap"
)

func TestLog(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	observer := adapter.New(zap.New(zapcore.NewCore(
		zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&output), zapcore.InfoLevel)))
	seen := time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)

	for _, event := range []utgard.Event{
		{Time: seen, Decoy: 1, Kind: "settings", Method: "GET", Status: 200, Client: "192.0.2.7"},
		{Time: seen, Signal: utgard.SignalBurst, Decoy: 1, Client: "line\nbreak"},
		{
			Time: seen, Signal: utgard.SignalDecoyKeyUsed, Critical: true, Method: "GET", Operation: "1.7.3",
			Key: utgard.KeyOrigin{Decoy: 1, Window: 7, Record: 3},
		},
	} {
		observer.Observe(t.Context(), event)
	}

	want := []map[string]any{
		{"level": "info", "signal": "", "critical": false, "client": "192.0.2.7", "status": 200.0, "key_origin": nil},
		{"level": "warn", "signal": "burst", "critical": false, "client": "line\nbreak", "key_origin": nil},
		{"level": "error", "signal": "decoy_key_used", "critical": true, "key_origin": "1.7.3", "operation": "1.7.3"},
	}

	decoder := json.NewDecoder(&output)

	for _, fields := range want {
		var got map[string]any

		err := decoder.Decode(&got)
		if err != nil {
			t.Fatal(err)
		}

		assertFields(t, got, fields)
	}

	if decoder.More() {
		t.Error("more than one line for an event")
	}
}

func assertFields(t *testing.T, got, want map[string]any) {
	t.Helper()

	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s = %v, want %v in %v", name, got[name], value, got)
		}
	}
}
