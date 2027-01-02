package telegram

import (
	"strings"
	"testing"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

func TestFormat(t *testing.T) {
	t.Parallel()

	got := Format(alerts.Alert{
		Severity: alerts.Critical, Guidance: "Review this client.", Service: "shop", Environment: "production",
		Event: utgard.Event{
			Time: time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC), Signal: utgard.SignalDecoyKeyUsed, Critical: true,
			Decoy: 2, Kind: "services", Method: "GET", Status: 200, Client: "192.0.2.7", Operation: "1.7.3",
			Key: utgard.KeyOrigin{Decoy: 1, Window: 7, Record: 3},
		},
	})

	want := `🔴 Critical · Utgard: Decoy key used

A client sent a key that only a decoy gives away.

Client: 192.0.2.7
Operation: 1.7.3
Request: GET on decoy 2 (services), status 200
Key from: decoy 1, record 3

Next step
Review this client.

Service: shop
Environment: production
Time: 2026-03-01 09:30:00 UTC`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestEverySignalHasAText(t *testing.T) {
	t.Parallel()

	titles := map[string]bool{}

	for _, signal := range []utgard.Signal{
		utgard.SignalDecoyKeyUsed, utgard.SignalKeyShared, utgard.SignalReleased, utgard.SignalFirstTouch,
		utgard.SignalExploration,
		utgard.SignalNonsenseProbe, utgard.SignalBurst, utgard.SignalTrapStarted, utgard.SignalTrapWon,
	} {
		titles[describe(signal).title] = true
	}

	if len(titles) != 9 || titles[describe("new").title] {
		t.Errorf("titles %v", titles)
	}
}

// A visitor controls the method and often the client reference.
func TestVisitorCannotShapeTheMessage(t *testing.T) {
	t.Parallel()

	hostile := "x\n\n🔵 Info\u202e" + strings.Repeat("y", 10_000)
	got := Format(alerts.Alert{Guidance: hostile, Service: hostile, Environment: hostile, Event: utgard.Event{
		Signal: utgard.SignalDecoyKeyUsed, Client: hostile, Method: hostile, Operation: hostile, Kind: hostile, Decoy: 1,
	}})

	// Telegram refuses messages above 4,096 characters.
	if len([]rune(got)) > 4096 || strings.Contains(got, "\n🔵") || strings.Contains(got, "\u202e") {
		t.Errorf("%d characters:\n%s", len([]rune(got)), got)
	}
}
