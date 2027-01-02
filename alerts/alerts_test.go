package alerts_test

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

var errSend = errors.New("send failed")

type recorder struct {
	lock   sync.Mutex
	alerts []alerts.Alert
	fail   func(context.Context) error
}

func (r *recorder) Send(ctx context.Context, alert alerts.Alert) error {
	r.lock.Lock()
	fail := r.fail
	r.lock.Unlock()

	if fail != nil {
		err := fail(ctx)
		if err != nil {
			return err
		}
	}

	r.lock.Lock()
	defer r.lock.Unlock()

	r.alerts = append(r.alerts, alert)

	return nil
}

func (r *recorder) setFailure(fail func(context.Context) error) {
	synctest.Wait()
	r.lock.Lock()
	defer r.lock.Unlock()

	r.fail = fail
}

func (r *recorder) sent() []alerts.Alert {
	synctest.Wait()
	r.lock.Lock()
	defer r.lock.Unlock()

	return append([]alerts.Alert(nil), r.alerts...)
}

func keyUsed(client string) utgard.Event {
	return utgard.Event{Signal: utgard.SignalDecoyKeyUsed, Critical: true, Client: client, Time: time.Now()}
}

func TestEachSignalHasASeverity(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := &recorder{}
		sink := newEngine(t, alerts.Config{Service: "shop", Environment: "test"}, target)

		for signal, want := range map[utgard.Signal]alerts.Severity{
			utgard.SignalFirstTouch:    alerts.Info,
			utgard.SignalNonsenseProbe: alerts.Warning,
			utgard.SignalBurst:         alerts.Warning,
			utgard.SignalExploration:   alerts.High,
			utgard.SignalTrapStarted:   alerts.High,
			utgard.SignalTrapWon:       alerts.High,
			utgard.SignalDecoyKeyUsed:  alerts.Critical,
			utgard.SignalKeyShared:     alerts.High,
			utgard.SignalReleased:      alerts.Info,
		} {
			sink.Observe(t.Context(), utgard.Event{Signal: signal, Client: "a"})

			sent := target.sent()

			got := sent[len(sent)-1]
			if got.Event.Signal != signal || got.Severity != want || got.Guidance == "" || got.Service != "shop" ||
				got.Environment != "test" {
				t.Errorf("%s: unexpected alert %+v", signal, got)
			}
		}

		before := len(target.sent())

		sink.Observe(t.Context(), utgard.Event{Client: "a"})

		if after := len(target.sent()); after != before {
			t.Error("an event without a signal raised an alert")
		}
	})
}

// Two clients with one key can be strangers, so an alert about the first must not hide the second.
func TestCooldownGroupsAClient(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := &recorder{}
		sink := newEngine(t, alerts.Config{Cooldown: time.Hour}, target)
		first, second, other := keyUsed("a"), keyUsed("b"), keyUsed("c")
		first.Operation, second.Operation = "1.2.3", "1.2.3"

		for _, event := range []utgard.Event{first, second, first, other} {
			sink.Observe(t.Context(), event)
		}

		if sent := target.sent(); len(sent) != 3 || sink.Stats().Suppressed != 1 {
			t.Errorf("sent %d, suppressed %d", len(sent), sink.Stats().Suppressed)
		}

		time.Sleep(time.Hour)
		sink.Observe(t.Context(), first)

		if sent := target.sent(); len(sent) != 4 {
			t.Errorf("sent %d after the cooldown", len(sent))
		}
	})
}

func TestFailedAlertIsNotSuppressed(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := &recorder{fail: func(context.Context) error { return errSend }}
		sink := newEngine(t, alerts.Config{}, target)

		sink.Observe(t.Context(), keyUsed("a"))
		target.setFailure(nil)
		sink.Observe(t.Context(), keyUsed("a"))

		if sent := target.sent(); len(sent) != 1 || sink.Stats().Failed != 1 || sink.Stats().Delivered != 1 {
			t.Errorf("sent %d, stats %+v", len(sent), sink.Stats())
		}
	})
}

func TestCriticalAlertsHaveTheirOwnLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := &recorder{}
		sink := newEngine(t, alerts.Config{PerMinute: 3, CriticalPerMinute: 2}, target)

		for i := range 10 {
			client := strconv.Itoa(i)
			sink.Observe(t.Context(), utgard.Event{Signal: utgard.SignalBurst, Client: client})
			sink.Observe(t.Context(), keyUsed(client))
		}

		if sent := target.sent(); len(sent) != 5 || sink.Stats().Limited != 15 {
			t.Errorf("sent %d, stats %+v", len(sent), sink.Stats())
		}

		time.Sleep(time.Minute)
		sink.Observe(t.Context(), keyUsed("later"))

		if sent := target.sent(); len(sent) != 6 {
			t.Errorf("sent %d after a minute", len(sent))
		}
	})
}

func TestFilters(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := &recorder{}
		sink := newEngine(t, alerts.Config{
			MinSeverity: alerts.High,
			Severities:  map[utgard.Signal]alerts.Severity{utgard.SignalBurst: alerts.High},
			Disabled:    []utgard.Signal{utgard.SignalExploration},
		}, target)

		for _, signal := range []utgard.Signal{
			utgard.SignalFirstTouch, utgard.SignalExploration, utgard.SignalBurst, utgard.SignalTrapWon,
		} {
			sink.Observe(t.Context(), utgard.Event{Signal: signal})
		}

		sent := target.sent()
		if len(sent) != 2 || sent[0].Event.Signal != utgard.SignalBurst || sent[1].Event.Signal != utgard.SignalTrapWon {
			t.Errorf("unexpected alerts %+v", sent)
		}
	})
}

func TestStuckNotifierDelaysNobody(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stuck := &recorder{fail: func(ctx context.Context) error {
			<-ctx.Done()

			return ctx.Err()
		}}
		broken := &recorder{fail: func(context.Context) error { panic("notifier") }}
		healthy := &recorder{}
		sink := newEngine(t, alerts.Config{}, stuck, broken, healthy)
		start := time.Now()

		sink.Observe(t.Context(), keyUsed("a"))

		if waited := time.Since(start); waited != 0 {
			t.Errorf("Observe waited %v", waited)
		}

		time.Sleep(time.Minute)

		if sent := healthy.sent(); len(sent) != 1 || sink.Stats().Failed != 2 {
			t.Errorf("sent %d, stats %+v", len(sent), sink.Stats())
		}
	})
}

func TestCloseDeliversQueuedAlerts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := &recorder{}
		sink := newEngine(t, alerts.Config{}, target)
		sink.Observe(t.Context(), keyUsed("a"))

		err := sink.Close(t.Context())
		if err != nil || len(target.sent()) != 1 {
			t.Errorf("sent %d before Close returned %v", len(target.sent()), err)
		}
	})
}

func TestConcurrentEvents(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const clients = 50

		target := &recorder{}
		sink := newEngine(t, alerts.Config{CriticalPerMinute: clients}, target)

		var group sync.WaitGroup

		for client := range clients {
			group.Go(func() {
				sink.Observe(t.Context(), keyUsed(strconv.Itoa(client)))
				sink.Observe(t.Context(), keyUsed(strconv.Itoa(client)))
			})
		}

		group.Wait()

		if sent := target.sent(); len(sent) != clients || sink.Stats().Suppressed != clients {
			t.Errorf("sent %d, stats %+v", len(sent), sink.Stats())
		}
	})
}

func TestNewRejects(t *testing.T) {
	t.Parallel()

	target := []alerts.Notifier{&recorder{}}

	for name, cfg := range map[string]alerts.Config{
		"no notifier":      {},
		"nil notifier":     {Notifiers: []alerts.Notifier{nil}},
		"negative limit":   {Notifiers: target, PerMinute: -1},
		"bad severity":     {Notifiers: target, MinSeverity: 9},
		"unknown signal":   {Notifiers: target, Disabled: []utgard.Signal{"other"}},
		"unknown override": {Notifiers: target, Severities: map[utgard.Signal]alerts.Severity{"other": alerts.High}},
		"bad override": {
			Notifiers: target, Severities: map[utgard.Signal]alerts.Severity{utgard.SignalBurst: -1},
		},
	} {
		_, err := alerts.New(cfg)
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func newEngine(t *testing.T, cfg alerts.Config, notifiers ...alerts.Notifier) *alerts.Engine {
	t.Helper()

	cfg.Notifiers = notifiers

	sink, err := alerts.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := sink.Close(context.Background())
		if err != nil {
			t.Error(err)
		}
	})

	return sink
}
