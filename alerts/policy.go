package alerts

import (
	"fmt"
	"maps"
	"slices"

	hp "github.com/bpradana/utgard"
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

var rules = map[hp.Signal]rule{
	"first_exploration":       {Warning, "Review the first link followed by this client in the journey."},
	"first_touch":             {Info, "Check whether a known scanner or internal tool visited this entry."},
	"broad_discovery":         {Warning, "Compare the entry paths with your inventory scanner's schedule."},
	"repeated_discovery":      {Warning, "Check the spacing of entry attempts for refreshes or automated retries."},
	"sustained_exploration":   {Warning, "Trace the links followed after the first discovery."},
	"repeated_traversal":      {Warning, "Compare repeated steps with browser backtracking or retries."},
	"invalid_references":      {Warning, "Check recent key rotations and route changes before investigating malformed links."},
	"cross_scenario":          {High, "Review which business areas the client moved between."},
	"focused_exploration":     {High, "Inspect the records visited in this scenario and check for scheduled tests."},
	"systematic_enumeration":  {High, "Review pagination in this client's history and compare it with real API access."},
	"deep_exploration":        {High, "Reconstruct the journey and review its deepest branch."},
	"budget_pressure":         {High, "Check the rejected limit and whether several users share this client identity."},
	"honeytoken_used":         {Critical, "Find the issuing journey and review subsequent access to real endpoints."},
	"cross_client_credential": {Critical, "Compare both clients' histories. Check for identity changes or key rotation."},
}

func (c *Config) validateFilters() error {
	if c.MinSeverity < Info || c.MinSeverity > Critical {
		return fmt.Errorf("invalid minimum severity")
	}

	c.Notifiers = slices.Clone(c.Notifiers)
	c.AllowedSignals = slices.Clone(c.AllowedSignals)
	c.DisabledSignals = slices.Clone(c.DisabledSignals)
	c.SeverityOverrides = maps.Clone(c.SeverityOverrides)

	for _, list := range [][]hp.Signal{c.AllowedSignals, c.DisabledSignals} {
		for _, sig := range list {
			if _, ok := rules[sig]; !ok {
				return fmt.Errorf("unknown signal %q", sig)
			}
		}
	}

	for sig, level := range c.SeverityOverrides {
		if _, ok := rules[sig]; !ok || level < Info || level > Critical {
			return fmt.Errorf("invalid severity override for %q", sig)
		}
	}

	return nil
}

func (c Config) classify(sig hp.Signal) (rule, bool) {
	r, ok := rules[sig]
	if override, found := c.SeverityOverrides[sig]; found {
		r.level = override
	}

	return r, ok && r.level >= c.MinSeverity && !slices.Contains(c.DisabledSignals, sig) &&
		(len(c.AllowedSignals) == 0 || slices.Contains(c.AllowedSignals, sig))
}
