package telegram

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

const (
	maxValue    = 96
	maxGuidance = 240
)

type text struct{ title, explanation string }

// Format returns the plain text of a message. Every value has a maximum length and stays on one line.
func Format(alert alerts.Alert) string {
	event := alert.Event
	described := describe(event.Signal)

	var message strings.Builder

	fmt.Fprintf(&message, "%s · Utgard: %s\n\n%s\n", badge(alert.Severity), described.title, described.explanation)

	line := func(name, value string) {
		value = clean(value, maxValue)
		if value != "" {
			fmt.Fprintf(&message, "\n%s: %s", name, value)
		}
	}

	line("Client", event.Client)
	line("Operation", event.Operation)
	line("Request", request(event))

	if event.Key != (utgard.KeyOrigin{}) {
		line("Key from", fmt.Sprintf("decoy %d, record %d", event.Key.Decoy, event.Key.Record))
	}

	if alert.Guidance != "" {
		fmt.Fprintf(&message, "\n\nNext step\n%s\n", clean(alert.Guidance, maxGuidance))
	}

	line("Service", alert.Service)
	line("Environment", alert.Environment)

	if !event.Time.IsZero() {
		line("Time", event.Time.UTC().Format(time.DateTime)+" UTC")
	}

	return message.String()
}

func badge(severity alerts.Severity) string {
	switch severity {
	case alerts.Critical:
		return "🔴 Critical"
	case alerts.High:
		return "🟠 High"
	case alerts.Warning:
		return "🟡 Warning"
	case alerts.Info:
	}

	return "🔵 Info"
}

// request says where the event happened. Decoy 0 is a real route or a trap.
func request(event utgard.Event) string {
	switch {
	case event.Decoy != 0:
		return fmt.Sprintf("%s on decoy %d (%s), status %d", event.Method, event.Decoy, event.Kind, event.Status)
	case event.Signal == utgard.SignalDecoyKeyUsed || event.Signal == utgard.SignalKeyShared:
		return event.Method + " on a real route or a trap"
	default:
		return event.Method
	}
}

func describe(signal utgard.Signal) text {
	known := map[utgard.Signal]text{
		utgard.SignalDecoyKeyUsed: {"Decoy key used", "A client sent a key that only a decoy gives away."},
		utgard.SignalKeyShared:    {"Decoy key used by several clients", "Another client used the same decoy key before."},
		utgard.SignalReleased:     {"Client released", "Someone ended the decision for this client."},
		utgard.SignalFirstTouch:   {"Decoy visited", "A client reached a decoy for the first time in 72 hours."},
		utgard.SignalExploration:  {"Records explored", "A client read three different decoy records."},
		utgard.SignalNonsenseProbe: {
			"Impossible path requested", "A client asked for a path or an ID that no response contains.",
		},
		utgard.SignalBurst:       {"Burst of requests", "A client sent 10 decoy requests within 10 seconds."},
		utgard.SignalTrapStarted: {"Trap started", "A client started a trap."},
		utgard.SignalTrapWon:     {"Trap won", "A client won a trap and received a decoy key."},
	}

	found, ok := known[signal]
	if !ok {
		return text{"Activity detected", "Review the recorded event."}
	}

	return found
}

// clean keeps a visitor from adding lines or hidden characters.
func clean(value string, limit int) string {
	printable := []rune(strings.Map(func(char rune) rune {
		if unicode.IsPrint(char) {
			return char
		}

		return ' '
	}, value))

	return strings.TrimSpace(string(printable[:min(limit, len(printable))]))
}
