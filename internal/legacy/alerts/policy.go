package alerts

import (
	"fmt"
	"maps"
	"slices"

	hp "github.com/bpradana/utgard/internal/legacy"
)

// Severity orders investigation priorities from Info through Critical.
type Severity int

// Notification priorities have no effect on application access.
const (
	Info Severity = iota
	Warning
	High
	Critical
)

type rule struct {
	level Severity
	step  string
}

func signalRule(sig hp.Signal) (rule, bool) {
	switch sig {
	case signalFollow:
		return rule{Warning, "Review the first link followed by this client in the journey."}, true
	case signalDiscovery:
		return rule{Info, "Check whether a known scanner or internal tool visited this entry."}, true
	case "broad_discovery":
		return rule{Warning, "Compare the entry paths with your inventory scanner's schedule."}, true
	case "repeated_discovery":
		return rule{Warning, "Check the spacing of entry attempts for refreshes or automated retries."}, true
	case "sustained_exploration":
		return rule{Warning, "Trace the links followed after the first discovery."}, true
	case "repeated_traversal":
		return rule{Warning, "Compare repeated steps with browser backtracking or retries."}, true
	case "invalid_references":
		return rule{Warning, "Check recent key rotations and route changes before investigating malformed links."}, true
	}

	return escalationRule(sig)
}

func escalationRule(sig hp.Signal) (rule, bool) {
	switch sig {
	case "cross_scenario":
		return rule{High, "Review which business areas the client moved between."}, true
	case "focused_exploration":
		return rule{High, "Inspect the records visited in this scenario and check for scheduled tests."}, true
	case "systematic_enumeration":
		return rule{High, "Review pagination in this client's history and compare it with real API access."}, true
	case signalDepth:
		return rule{High, "Reconstruct the journey and review its deepest branch."}, true
	case signalBudget:
		return rule{High, "Check the rejected limit and whether several users share this client identity."}, true
	case signalToken:
		return rule{Critical, "Find the issuing journey and review subsequent access to real endpoints."}, true
	case signalShared:
		return rule{Critical, "Compare both clients' histories. Check for identity changes or key rotation."}, true
	}

	return rule{}, false
}

func (cfg *Config) validateFilters() error {
	if cfg.MinSeverity < Info || cfg.MinSeverity > Critical {
		return alertError("invalid minimum severity")
	}

	cfg.Notifiers = slices.Clone(cfg.Notifiers)
	cfg.AllowedSignals = slices.Clone(cfg.AllowedSignals)
	cfg.DisabledSignals = slices.Clone(cfg.DisabledSignals)
	cfg.SeverityOverrides = maps.Clone(cfg.SeverityOverrides)

	err := cfg.validateSignals()
	if err != nil {
		return err
	}

	return cfg.validateOverrides()
}

func (cfg *Config) validateSignals() error {
	for _, list := range [][]hp.Signal{cfg.AllowedSignals, cfg.DisabledSignals} {
		for _, sig := range list {
			if _, ok := signalRule(sig); !ok {
				return alertError(fmt.Sprintf("unknown signal %q", sig))
			}
		}
	}

	return nil
}

func (cfg *Config) validateOverrides() error {
	for sig, level := range cfg.SeverityOverrides {
		if _, ok := signalRule(sig); !ok || level < Info || level > Critical {
			return alertError(fmt.Sprintf("invalid severity override for %q", sig))
		}
	}

	return nil
}

func (cfg *Config) classify(sig hp.Signal) (rule, bool) {
	classification, ok := signalRule(sig)
	if override, found := cfg.SeverityOverrides[sig]; found {
		classification.level = override
	}

	return classification, ok && classification.level >= cfg.MinSeverity &&
		!slices.Contains(cfg.DisabledSignals, sig) &&
		(len(cfg.AllowedSignals) == 0 || slices.Contains(cfg.AllowedSignals, sig))
}
