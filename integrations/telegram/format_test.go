package telegram_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	subject "github.com/bpradana/utgard/integrations/telegram"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

type recorder struct {
	messages []alerts.Alert
}

func (*recorder) Destination() string { return "offline" }

func (record *recorder) Send(_ context.Context, alert alerts.Alert) error {
	record.messages = append(record.messages, alert)

	return nil
}

const (
	pageSignal  = "systematic_enumeration"
	shareSignal = "cross_client_credential"
	tokenSignal = "honeytoken_used"
)

type notificationCase struct {
	signal   hp.Signal
	severity alerts.Severity
	phrase   string
}

func TestNotificationText(t *testing.T) {
	t.Parallel()

	for _, tc := range []notificationCase{
		{"first_touch", alerts.Info, "fictional API endpoint"},
		{"broad_discovery", alerts.Warning, "7 distinct entry routes"},
		{"repeated_discovery", alerts.Warning, "7 entry attempts"},
		{"sustained_exploration", alerts.Warning, "depth of 7 links"},
		{"repeated_traversal", alerts.Warning, "7 return visits"},
		{"invalid_references", alerts.Warning, "7 invalid continuation links"},
		{"cross_scenario", alerts.High, "7 distinct scenarios"},
		{"focused_exploration", alerts.High, "7 distinct records in one scenario"},
		{pageSignal, alerts.High, "7 previously unseen records in 4 minutes"},
		{"budget_pressure", alerts.High, "7 requests rejected"},
		{"deep_exploration", alerts.High, "depth of 7 links"},
		{tokenSignal, alerts.Critical, "submitted a synthetic credential"},
		{shareSignal, alerts.Critical, "Submitted by: abcdefgh"},
	} {
		t.Run(string(tc.signal), func(t *testing.T) {
			t.Parallel()

			sink := new(recorder)
			policy := alerts.DefaultPolicy()
			policy.Depth = 6

			worker, err := alerts.New(alerts.Config{
				Policy: policy, Timezone: "Asia/Jakarta",
				Notifiers: []alerts.Notifier{sink},
			})
			if err != nil {
				t.Fatal(err)
			}

			event, threshold := tc.event()
			worker.Observe(t.Context(), event)
			event.Behavior.Evidence[0].Count = 99

			err = worker.Close(t.Context())
			if err != nil || len(sink.messages) != 1 {
				t.Fatal(err, sink.messages)
			}

			tc.check(t, sink.messages[0], threshold)
		})
	}
}

func (tc notificationCase) event() (hp.Event, string) {
	event := hp.Event{
		Status: 200, ClientID: "private", UserAgent: "private",
		ClientRef: "abcdefghprivate", OriginRef: "12345678private",
		Journey: "journey", Signals: []hp.Signal{tc.signal},
		Timestamp: time.Date(2026, 12, 31, 8, 4, 0, 0, time.UTC),
	}

	event.Behavior = hp.Behavior{
		Journeys: 3, MaximumDepth: 14, Scenarios: 2,
		Evidence: []hp.Evidence{{Signal: tc.signal, Count: 7, Threshold: 6, Window: 15 * time.Minute}},
	}
	threshold := "7 observed · threshold 6 within 15 minutes"

	switch tc.signal {
	case pageSignal:
		event.Behavior.Evidence[0].Elapsed = 4 * time.Minute
	case "first_touch":
		event.Kind = "discovery"
	case "deep_exploration":
		event.Depth = 7
		threshold = "Alert threshold: 6"
	case shareSignal, tokenSignal:
		event.Kind = tokenSignal
		event.CrossClient = tc.signal == shareSignal
	}

	return event, threshold
}

func (tc notificationCase) check(t *testing.T, alert alerts.Alert, threshold string) {
	t.Helper()

	msg := subject.Format(alert)
	if alert.Severity != tc.severity || alert.Signal != tc.signal || alert.Guidance == "" ||
		alert.Event.ClientID != "" || strings.Contains(msg, "private") {
		t.Fatal(msg)
	}

	tc.checkText(t, msg, threshold)
}

func (tc notificationCase) checkText(t *testing.T, msg, threshold string) {
	t.Helper()

	for _, want := range []string{
		tc.phrase, "abcdefgh", "Journeys: 3", "Maximum depth: 14",
		"Recommended action", "2026-12-31 15:04 WIB", threshold,
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("missing %q in %s", want, msg)
		}
	}
}

func TestEvidencePipeline(t *testing.T) {
	t.Parallel()

	sink := new(recorder)

	worker, err := alerts.New(alerts.Config{
		Notifiers:      []alerts.Notifier{sink},
		AllowedSignals: []hp.Signal{pageSignal, shareSignal, tokenSignal},
	})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()

	engine, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("a", 32)),
		hp.WithClock(func() time.Time { return now }), hp.WithHoneytokens("configuration"), hp.WithObserver(worker))
	if err != nil {
		t.Fatal(err)
	}

	key := walkHistory(t, engine, &now)
	engine.HandleWithMetadata(t.Context(), hp.Request{Method: "GET", Path: "/real"},
		hp.Metadata{ClientID: "reader", Header: func(string) string { return key }})

	err = worker.Close(t.Context())
	if err != nil || len(sink.messages) != 2 {
		t.Fatal(err, sink.messages)
	}

	for _, alert := range sink.messages {
		checkEvidence(t, alert, key, engine)
	}
}

func walkHistory(t *testing.T, engine *hp.Engine, clock *time.Time) string {
	t.Helper()

	path := "/api/config"

	var key string

	for index := range 6 {
		out, _ := engine.HandleWithMetadata(t.Context(), hp.Request{Method: "GET", Path: path},
			hp.Metadata{ClientID: "issuer"})

		var record hp.Record

		err := json.Unmarshal(out.Body, &record)
		if err != nil || out.Status != 200 {
			t.Fatal(out.Status, err)
		}

		if index == 0 {
			key = extractToken(t, record)
		}

		path = record.Links["next"]
		*clock = clock.Add(time.Minute)
	}

	return key
}

func checkEvidence(t *testing.T, alert alerts.Alert, key string, engine *hp.Engine) {
	t.Helper()

	msg := subject.Format(alert)
	switch alert.Signal {
	case pageSignal:
		if !strings.Contains(msg, "5 previously unseen records in 4 minutes") ||
			!strings.Contains(msg, "threshold 5 within 15 minutes") {
			t.Fatal(msg)
		}
	case shareSignal:
		if !safeTokenMessage(msg, key, engine) ||
			!strings.Contains(msg, "Submitted by: "+engine.ClientRef("reader")[:8]) {
			t.Fatal(msg)
		}
	default:
		t.Fatal(msg)
	}
}

func TestBoundedText(t *testing.T) {
	t.Parallel()

	alert := alerts.Alert{
		Signal: "repeated_discovery", Service: strings.Repeat("🟢", 5000),
		Environment: "live\nInjected", Event: hp.Event{Behavior: hp.Behavior{Incomplete: true, HistoryTruncated: true}},
	}

	msg := subject.Format(alert)
	if !utf8.ValidString(msg) || len(msg) > 2000 || strings.Contains(msg, "\nInjected") ||
		!strings.Contains(msg, "unavailable") || !strings.Contains(msg, "incomplete") {
		t.Fatal(msg)
	}

	alert.Evidence = hp.Evidence{Count: 1, Threshold: 1, Window: time.Minute}
	if !strings.Contains(subject.Format(alert), "1 entry attempt within 1 minute.") {
		t.Fatal(subject.Format(alert))
	}
}

func TestFirstFollowText(t *testing.T) {
	t.Parallel()

	text := subject.Format(alerts.Alert{Signal: "first_exploration", Kind: "exploration", Severity: alerts.Warning})
	if !strings.Contains(text, "First link followed") || strings.Contains(text, "Deep exploration") {
		t.Fatal(text)
	}
}

func extractToken(t *testing.T, record hp.Record) string {
	t.Helper()

	key, ok := record.Fields["api_key"].(string)
	if !ok {
		t.Fatal("missing token")
	}

	return key
}

func safeTokenMessage(msg, key string, engine *hp.Engine) bool {
	return !strings.Contains(msg, key) && strings.Contains(msg, "Issued to: "+engine.ClientRef("issuer")[:8])
}
