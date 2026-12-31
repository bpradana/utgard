package telegram

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/bpradana/utgard/alerts"
)

// Format produces bounded plain text. Only derived references identify clients.
func Format(alert alerts.Alert) string {
	title, explanation := describe(alert)
	badges := map[alerts.Severity]string{
		alerts.Info: "🔵 Info", alerts.Warning: "🟡 Warning", alerts.High: "🟠 High", alerts.Critical: "🔴 Critical",
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "%s · Utgard — %s\n\n%s\n", badges[alert.Severity], title, explanation)

	line := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&builder, "\n%s: %s", key, clean(value, 96))
		}
	}

	writeEvent(alert, line)
	writeEvidence(&builder, alert)
	writeActivity(&builder, alert)

	if alert.Guidance != "" {
		fmt.Fprintf(&builder, "\n\nRecommended action\n%s", clean(alert.Guidance, 240))
	}

	builder.WriteString("\n")
	line("Service", alert.Service)
	line("Environment", alert.Environment)

	if !alert.Time.IsZero() {
		line("Timestamp", alert.Time.Format("2006-01-02 15:04 MST"))
	}

	return builder.String()
}

func writeEvent(alert alerts.Alert, line func(string, string)) {
	event := alert.Event
	if alert.Signal == "cross_client_credential" {
		line("Issued to", clean(event.OriginRef, 8))
		line("Submitted by", clean(event.ClientRef, 8))
	} else {
		line("Client", clean(event.ClientRef, 8))
	}

	if alert.Kind == "honeytoken_used" {
		line("Origin", event.Scenario)
	} else {
		line("Scenario", event.Scenario)
	}

	line("Resource", event.Resource)
	line("Journey", event.Journey)
	line("Limit", event.BudgetReason)
}

func writeEvidence(builder *strings.Builder, alert alerts.Alert) {
	evidence := alert.Evidence
	if evidence.Threshold > 0 {
		builder.WriteString("\n\nEvidence")

		if evidence.Window > 0 {
			fmt.Fprintf(builder, "\n• %d observed · threshold %d within %s", evidence.Count,
				evidence.Threshold, duration(evidence.Window))
		} else {
			fmt.Fprintf(builder, "\n• Alert threshold: %d", evidence.Threshold)
		}
	}
}

func writeActivity(builder *strings.Builder, alert alerts.Alert) {
	summary := alert.Event.Behavior
	if summary.Journeys > 0 {
		fmt.Fprintf(builder, "\n\nClient activity over 15 minutes\n• Journeys: %d\n• Scenarios: %d"+
			"\n• Unique records: %d\n• Maximum depth: %d", summary.Journeys, summary.Scenarios,
			summary.Entities, summary.MaximumDepth)
	}

	if summary.Incomplete {
		builder.WriteString("\nMeasurements may be incomplete.")
	}

	if summary.HistoryTruncated {
		builder.WriteString("\nOnly part of the activity history is available.")
	}
}

func clean(summary string, limit int) string {
	var builder strings.Builder

	for _, char := range summary {
		if limit == 0 {
			break
		}

		if !unicode.IsPrint(char) {
			char = ' '
		}

		builder.WriteRune(char)

		limit--
	}

	return strings.TrimSpace(builder.String())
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

func observation(alert alerts.Alert, unit string) string {
	evidence := alert.Evidence
	if evidence.Threshold == 0 {
		return "The client crossed the detection threshold. Detailed counts are unavailable."
	}

	period := ""
	if evidence.Elapsed > 0 {
		period = " in " + duration(evidence.Elapsed)
	} else if evidence.Window > 0 {
		period = " within " + duration(evidence.Window)
	}

	return "The client " + unit + period + "."
}

func describe(alert alerts.Alert) (string, string) {
	evidence := alert.Evidence
	observed := func(unit string) string { return observation(alert, unit) }

	switch alert.Signal {
	case "cross_client_credential":
		return "Cross-client credential use",
			"A synthetic credential issued to one client was submitted by another."
	case "first_exploration":
		return "First link followed", "This client followed a link in the journey for the first time."
	case "first_touch":
		if alert.Event.Kind == "method_not_allowed" {
			return "Decoy method rejected", fmt.Sprintf("The client attempted %s on a decoy (HTTP %d).",
				clean(alert.Event.Method, 16), alert.Event.Status)
		}

		return "Decoy discovered", "A client accessed a fictional API endpoint."
	case "broad_discovery":
		return "Broad discovery", observed("visited " + quantity(evidence.Count, "distinct entry route"))
	case "repeated_discovery":
		return "Repeated discovery", observed("made " + quantity(evidence.Count, "entry attempt"))
	}

	return describeBehavior(alert)
}

func describeBehavior(alert alerts.Alert) (string, string) {
	evidence := alert.Evidence
	observed := func(unit string) string { return observation(alert, unit) }

	switch alert.Signal {
	case "sustained_exploration":
		return "Sustained exploration", observed("reached a depth of " + quantity(evidence.Count, "link"))
	case "repeated_traversal":
		return "Repeated traversal", observed("made " + quantity(evidence.Count, "return visit") +
			" to previously seen records")
	case "invalid_references":
		return "Invalid references", observed("submitted " + quantity(evidence.Count, "invalid continuation link"))
	case "cross_scenario":
		return "Cross-scenario exploration", observed("visited " + quantity(evidence.Count, "distinct scenario"))
	case "focused_exploration":
		return "Focused exploration", observed("opened " + quantity(evidence.Count,
			"distinct record") + " in one scenario")
	case "systematic_enumeration":
		return "Systematic enumeration", observed("followed pagination links to " +
			quantity(evidence.Count, "previously unseen record"))
	case "budget_pressure":
		return "Budget pressure", observed("had " + quantity(evidence.Count,
			"request") + " rejected by admission limits")
	}

	return describeKind(alert)
}

func describeKind(alert alerts.Alert) (string, string) {
	switch alert.Kind {
	case "discovery":
		return "Decoy discovered", "A client accessed a fictional API endpoint."
	case "honeytoken_used":
		return "Honeytoken use", "A client submitted a synthetic credential issued by Utgard."
	case "deep":
		return "Deep exploration", "A request reached a journey depth of " + quantity(alert.Event.Depth,
			"link") + "."
	case "traffic":
		return "Sustained traffic", fmt.Sprintf("Utgard observed %s over %s.", quantity(alert.Count,
			"request"), duration(alert.Window))
	case "budget":
		return "Resource budget exhausted", fmt.Sprintf("Utgard rejected %s over %s due to %s.",
			quantity(alert.Count, "request"), duration(alert.Window), clean(alert.Reason, 64))
	case "failure":
		return "Engine failure", "Utgard could not prepare a response (" + clean(alert.Reason, 64) + ")."
	default:
		return "Activity detected", "Review the recorded event."
	}
}
