package telegram

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/bpradana/utgard/alerts"
)

// Format produces bounded plain text. Only derived references identify clients.
func Format(a alerts.Alert) string {
	title, explanation := describe(a)
	badges := map[alerts.Severity]string{
		alerts.Info: "🔵 Info", alerts.Warning: "🟡 Warning", alerts.High: "🟠 High", alerts.Critical: "🔴 Critical",
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s · Utgard — %s\n\n%s\n", badges[a.Severity], title, explanation)

	line := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&b, "\n%s: %s", key, clean(value, 96))
		}
	}

	v := a.Event
	if a.Signal == "cross_client_credential" {
		line("Issued to", clean(v.OriginRef, 8))
		line("Submitted by", clean(v.ClientRef, 8))
	} else {
		line("Client", clean(v.ClientRef, 8))
	}

	if a.Kind == "honeytoken_used" {
		line("Origin", v.Scenario)
	} else {
		line("Scenario", v.Scenario)
	}

	line("Resource", v.Resource)
	line("Journey", v.Journey)
	line("Limit", v.BudgetReason)

	m := a.Evidence
	if m.Threshold > 0 {
		b.WriteString("\n\nEvidence")

		if m.Window > 0 {
			fmt.Fprintf(&b, "\n• %d observed · threshold %d within %s", m.Count, m.Threshold, duration(m.Window))
		} else {
			fmt.Fprintf(&b, "\n• Alert threshold: %d", m.Threshold)
		}
	}

	s := v.Behavior
	if s.Journeys > 0 {
		fmt.Fprintf(&b, "\n\nClient activity over 15 minutes\n• Journeys: %d\n• Scenarios: %d\n• Unique records: %d\n• Maximum depth: %d", s.Journeys, s.Scenarios, s.Entities, s.MaximumDepth)
	}

	if s.Incomplete {
		b.WriteString("\nMeasurements may be incomplete.")
	}

	if s.HistoryTruncated {
		b.WriteString("\nOnly part of the activity history is available.")
	}

	if a.Guidance != "" {
		fmt.Fprintf(&b, "\n\nRecommended action\n%s", clean(a.Guidance, 240))
	}

	b.WriteString("\n")
	line("Service", a.Service)
	line("Environment", a.Environment)

	if !a.Time.IsZero() {
		line("Timestamp", a.Time.Format("2006-01-02 15:04 MST"))
	}

	return b.String()
}

func clean(s string, limit int) string {
	var b strings.Builder

	for _, r := range s {
		if limit == 0 {
			break
		}

		if !unicode.IsPrint(r) {
			r = ' '
		}

		b.WriteRune(r)

		limit--
	}

	return strings.TrimSpace(b.String())
}

func duration(d time.Duration) string {
	if d > 0 && d%time.Minute == 0 {
		return quantity(uint64(d/time.Minute), "minute")
	}

	return d.String()
}

func quantity[T int64 | uint64](n T, unit string) string {
	if n != 1 {
		unit += "s"
	}

	return fmt.Sprintf("%d %s", n, unit)
}

func describe(a alerts.Alert) (string, string) {
	m := a.Evidence
	observed := func(unit string) string {
		if m.Threshold == 0 {
			return "The client crossed the detection threshold. Detailed counts are unavailable."
		}

		period := ""
		if m.Elapsed > 0 {
			period = " in " + duration(m.Elapsed)
		} else if m.Window > 0 {
			period = " within " + duration(m.Window)
		}

		return "The client " + unit + period + "."
	}

	switch a.Signal {
	case "first_exploration":
		return "First link followed", "This client followed a link in the journey for the first time."
	case "first_touch":
		if a.Event.Kind == "method_not_allowed" {
			return "Decoy method rejected", fmt.Sprintf("The client attempted %s on a decoy (HTTP %d).", clean(a.Event.Method, 16), a.Event.Status)
		}

		return "Decoy discovered", "A client accessed a fictional API endpoint."
	case "broad_discovery":
		return "Broad discovery", observed("visited " + quantity(m.Count, "distinct entry route"))
	case "repeated_discovery":
		return "Repeated discovery", observed("made " + quantity(m.Count, "entry attempt"))
	case "sustained_exploration":
		return "Sustained exploration", observed("reached a depth of " + quantity(m.Count, "link"))
	case "repeated_traversal":
		return "Repeated traversal", observed("made " + quantity(m.Count, "return visit") + " to previously seen records")
	case "invalid_references":
		return "Invalid references", observed("submitted " + quantity(m.Count, "invalid continuation link"))
	case "cross_scenario":
		return "Cross-scenario exploration", observed("visited " + quantity(m.Count, "distinct scenario"))
	case "focused_exploration":
		return "Focused exploration", observed("opened " + quantity(m.Count, "distinct record") + " in one scenario")
	case "systematic_enumeration":
		return "Systematic enumeration", observed("followed pagination links to " + quantity(m.Count, "previously unseen record"))
	case "budget_pressure":
		return "Budget pressure", observed("had " + quantity(m.Count, "request") + " rejected by admission limits")
	case "cross_client_credential":
		return "Cross-client credential use", "A synthetic credential issued to one client was submitted by another."
	}

	switch a.Kind {
	case "discovery":
		return "Decoy discovered", "A client accessed a fictional API endpoint."
	case "honeytoken_used":
		return "Honeytoken use", "A client submitted a synthetic credential issued by Utgard."
	case "deep":
		return "Deep exploration", "A request reached a journey depth of " + quantity(a.Event.Depth, "link") + "."
	case "traffic":
		return "Sustained traffic", fmt.Sprintf("Utgard observed %s over %s.", quantity(a.Count, "request"), duration(a.Window))
	case "budget":
		return "Resource budget exhausted", fmt.Sprintf("Utgard rejected %s over %s due to %s.", quantity(a.Count, "request"), duration(a.Window), clean(a.Reason, 64))
	case "failure":
		return "Engine failure", "Utgard could not render a response (" + clean(a.Reason, 64) + ")."
	default:
		return "Activity detected", "Review the recorded event."
	}
}
