package telegram

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

type recorder struct {
	messages []alerts.Alert
}

func (*recorder) Destination() string { return "offline" }

func (r *recorder) Send(_ context.Context, a alerts.Alert) error {
	r.messages = append(r.messages, a)
	return nil
}

func TestNotificationText(t *testing.T) {
	for _, tc := range []struct {
		signal   hp.Signal
		severity alerts.Severity
		phrase   string
	}{
		{"first_touch", alerts.Info, "fictional API endpoint"},
		{"broad_discovery", alerts.Warning, "7 distinct entry routes"},
		{"repeated_discovery", alerts.Warning, "7 entry attempts"},
		{"sustained_exploration", alerts.Warning, "depth of 7 links"},
		{"repeated_traversal", alerts.Warning, "7 return visits"},
		{"invalid_references", alerts.Warning, "7 invalid continuation links"},
		{"cross_scenario", alerts.High, "7 distinct scenarios"},
		{"focused_exploration", alerts.High, "7 distinct records in one scenario"},
		{"systematic_enumeration", alerts.High, "7 previously unseen records in 4 minutes"},
		{"budget_pressure", alerts.High, "7 requests rejected"},
		{"deep_exploration", alerts.High, "depth of 7 links"},
		{"honeytoken_used", alerts.Critical, "submitted a synthetic credential"},
		{"cross_client_credential", alerts.Critical, "Submitted by: abcdefgh"},
	} {
		t.Run(string(tc.signal), func(t *testing.T) {
			sink := new(recorder)
			policy := alerts.DefaultPolicy()
			policy.Depth = 6

			worker, err := alerts.New(alerts.Config{Policy: policy, Timezone: "Asia/Jakarta", Notifiers: []alerts.Notifier{sink}})
			if err != nil {
				t.Fatal(err)
			}

			v := hp.Event{
				Status: 200, ClientID: "private", UserAgent: "private",
				ClientRef: "abcdefghprivate", OriginRef: "12345678private",
				Journey: "journey", Signals: []hp.Signal{tc.signal},
				Timestamp: time.Date(2026, 12, 31, 8, 4, 0, 0, time.UTC),
			}

			v.Behavior = hp.Behavior{
				Journeys: 3, MaximumDepth: 14, Scenarios: 2,
				Evidence: []hp.Evidence{{Signal: tc.signal, Count: 7, Threshold: 6, Window: 15 * time.Minute}},
			}
			threshold := "7 observed · threshold 6 within 15 minutes"

			switch tc.signal {
			case "systematic_enumeration":
				v.Behavior.Evidence[0].Elapsed = 4 * time.Minute
			case "first_touch":
				v.Kind = "discovery"
			case "deep_exploration":
				v.Depth = 7
				threshold = "Alert threshold: 6"
			case "cross_client_credential", "honeytoken_used":
				v.Kind = "honeytoken_used"
				v.CrossClient = tc.signal == "cross_client_credential"
			}

			worker.Observe(t.Context(), v)
			v.Behavior.Evidence[0].Count = 99

			if err := worker.Close(t.Context()); err != nil || len(sink.messages) != 1 {
				t.Fatal(err, sink.messages)
			}

			a := sink.messages[0]

			msg := Format(a)
			if a.Severity != tc.severity || a.Signal != tc.signal || a.Guidance == "" || a.Event.ClientID != "" || strings.Contains(msg, "private") {
				t.Fatal(msg)
			}

			for _, want := range []string{tc.phrase, "abcdefgh", "Journeys: 3", "Maximum depth: 14", "Recommended action", "2026-12-31 15:04 WIB", threshold} {
				if !strings.Contains(msg, want) {
					t.Fatalf("missing %q in %s", want, msg)
				}
			}
		})
	}
}

func TestEvidencePipeline(t *testing.T) {
	sink := new(recorder)

	worker, err := alerts.New(alerts.Config{Notifiers: []alerts.Notifier{sink}, AllowedSignals: []hp.Signal{"systematic_enumeration", "cross_client_credential", "honeytoken_used"}})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()

	engine, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("a", 32)), hp.WithClock(func() time.Time { return now }), hp.WithHoneytokens("configuration"), hp.WithObserver(worker))
	if err != nil {
		t.Fatal(err)
	}

	path := "/api/config"

	var key string

	for i := 0; i < 6; i++ {
		out, _ := engine.HandleWithMetadata(t.Context(), hp.Request{Method: "GET", Path: path}, hp.Metadata{ClientID: "issuer"})

		var r hp.Record
		if err := json.Unmarshal(out.Body, &r); err != nil || out.Status != 200 {
			t.Fatal(out.Status, err)
		}

		if i == 0 {
			key, _ = r.Fields["api_key"].(string)
		}

		path = r.Links["next"]
		now = now.Add(time.Minute)
	}

	engine.HandleWithMetadata(t.Context(), hp.Request{Method: "GET", Path: "/real"}, hp.Metadata{ClientID: "reader", Header: func(string) string { return key }})

	if err := worker.Close(t.Context()); err != nil || len(sink.messages) != 2 {
		t.Fatal(err, sink.messages)
	}

	for _, a := range sink.messages {
		msg := Format(a)
		switch a.Signal {
		case "systematic_enumeration":
			if !strings.Contains(msg, "5 previously unseen records in 4 minutes") || !strings.Contains(msg, "threshold 5 within 15 minutes") {
				t.Fatal(msg)
			}
		case "cross_client_credential":
			if strings.Contains(msg, key) || !strings.Contains(msg, "Issued to: "+engine.ClientRef("issuer")[:8]) || !strings.Contains(msg, "Submitted by: "+engine.ClientRef("reader")[:8]) {
				t.Fatal(msg)
			}
		default:
			t.Fatal(msg)
		}
	}
}

func TestBoundedText(t *testing.T) {
	a := alerts.Alert{Signal: "repeated_discovery", Service: strings.Repeat("🟢", 5000), Environment: "live\nInjected", Event: hp.Event{Behavior: hp.Behavior{Incomplete: true, HistoryTruncated: true}}}

	msg := Format(a)
	if !utf8.ValidString(msg) || len(msg) > 2000 || strings.Contains(msg, "\nInjected") || !strings.Contains(msg, "unavailable") || !strings.Contains(msg, "incomplete") {
		t.Fatal(msg)
	}

	a.Evidence = hp.Evidence{Count: 1, Threshold: 1, Window: time.Minute}
	if !strings.Contains(Format(a), "1 entry attempt within 1 minute.") {
		t.Fatal(Format(a))
	}
}

func TestFirstFollowText(t *testing.T) {
	text := Format(alerts.Alert{Signal: "first_exploration", Kind: "exploration", Severity: alerts.Warning})
	if !strings.Contains(text, "First link followed") || strings.Contains(text, "Deep exploration") {
		t.Fatal(text)
	}
}
