package alerts

import "github.com/bpradana/utgard"

// Severity orders alerts from Info to Critical.
type Severity int

const (
	// Info needs no action on its own.
	Info Severity = iota
	// Warning deserves a look.
	Warning
	// High deserves a prompt look.
	High
	// Critical means a client used something that only a decoy gives away.
	Critical
)

type rule struct {
	severity Severity
	guidance string
}

// rules returns the default severity and the next step for each signal.
func rules() map[utgard.Signal]rule {
	return map[utgard.Signal]rule{
		utgard.SignalFirstTouch: {Info, "Check whether a known scanner or an internal tool visited the decoy."},
		utgard.SignalNonsenseProbe: {
			Warning, "Look for guessed paths from this client. Tools often test a nonsense path first.",
		},
		utgard.SignalBurst:       {Warning, "Compare the time with scheduled scans and load tests."},
		utgard.SignalExploration: {High, "Review everything this client requested, including real routes."},
		utgard.SignalTrapStarted: {High, "Review everything this client requested, including real routes."},
		utgard.SignalTrapWon:     {High, "Watch for the decoy key that this client just received."},
		utgard.SignalDecoyKeyUsed: {
			Critical, "Review this client's access to real routes. The key exists only in a decoy.",
		},
		utgard.SignalReleased: {Info, "Check that a colleague released this client on purpose."},
		utgard.SignalKeyShared: {
			High, "Review the access of each client with this key. They can be one visitor or several.",
		},
	}
}
