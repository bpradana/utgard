package utgard_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard"
)

var (
	errBroken      = errors.New("broken")
	errUnknownKind = errors.New("unknown kind")
)

type page struct {
	Data  []map[string]any `json:"data"`
	Page  int              `json:"page"`
	Total int              `json:"total"`
}

// eventLog collects events. Tests read it inside a synctest bubble, where synctest.Wait proves that the queue is empty.
type eventLog struct {
	lock   sync.Mutex
	events []utgard.Event
}

func (l *eventLog) Observe(_ context.Context, event utgard.Event) {
	l.lock.Lock()
	defer l.lock.Unlock()

	l.events = append(l.events, event)
}

func (l *eventLog) all() []utgard.Event {
	synctest.Wait()
	l.lock.Lock()
	defer l.lock.Unlock()

	return slices.Clone(l.events)
}

func (l *eventLog) reset() {
	l.all()
	l.lock.Lock()
	defer l.lock.Unlock()

	l.events = nil
}

func (l *eventLog) critical() []utgard.Event {
	var found []utgard.Event

	for _, event := range l.all() {
		if event.Critical {
			found = append(found, event)
		}
	}

	return found
}

// tableSource serves one kind, "things", from a slice. Failures start after New has counted the records.
type tableSource struct {
	records []utgard.Record
	err     error
	panics  bool
	hidden  uint64 // Records that exist but are beyond Count.
}

func (s *tableSource) Count(kind string) (uint64, error) {
	if kind != "things" {
		return 0, errUnknownKind
	}

	return uint64(len(s.records)) - s.hidden, nil
}

func (s *tableSource) Record(_ string, index uint64) (utgard.Record, error) {
	if s.panics {
		panic("source")
	}

	return s.records[index], s.err
}

func config() utgard.Config {
	secret := make([]byte, 32)
	for i := range secret {
		secret[i] = byte(i)
	}

	return utgard.Config{
		Secret: secret,
		Decoys: []utgard.Decoy{
			{Path: settingsPath, Kind: "settings", ID: settingsID, Issues: true},
			{Path: servicesPath, Kind: "services", ID: servicesID, Requires: settingsID},
			{Path: usersPath, Kind: usersKind, ID: usersID},
		},
	}
}

func tableConfig(source utgard.Source) utgard.Config {
	cfg := config()
	cfg.Source = source
	cfg.Decoys = []utgard.Decoy{{Path: "/api/things", Kind: "things", ID: 1}}

	return cfg
}

func newEngine(t *testing.T, cfg utgard.Config) *utgard.Engine {
	t.Helper()

	engine, err := utgard.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		_ = engine.Close(ctx) //nolint:errcheck // Tests with a stuck observer end at the deadline.
	})

	return engine
}

func unreachable(t *testing.T) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("%s %s reached the host", r.Method, r.URL)
	})
}

func do(handler http.Handler, method, target string, header http.Header) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(context.Background(), method, target, nil)
	if header != nil {
		request.Header = header
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	return recorder
}

func get(t *testing.T, handler http.Handler, target string, header http.Header, into any) {
	t.Helper()

	response := do(handler, http.MethodGet, target, header)
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("GET %s: %d %s", target, response.Code, response.Body)
	}

	err := json.Unmarshal(response.Body.Bytes(), into)
	if err != nil {
		t.Fatal(err)
	}
}

func list(t *testing.T, handler http.Handler, target string, header http.Header) page {
	t.Helper()

	var result page

	get(t, handler, target, header, &result)

	return result
}

func fetch(t *testing.T, handler http.Handler, target string) map[string]any {
	t.Helper()

	var record map[string]any

	get(t, handler, target, nil, &record)

	return record
}

func text(t *testing.T, record map[string]any, name string) string {
	t.Helper()

	value, ok := record[name].(string)
	if !ok || value == "" {
		t.Fatalf("%s is missing from %v", name, record)
	}

	return value
}

// leakedKey follows the first settings record, as a visitor would, and returns the key it shows.
func leakedKey(t *testing.T, handler http.Handler) string {
	t.Helper()

	id := text(t, list(t, handler, settingsPath, nil).Data[0], "id")

	return text(t, fetch(t, handler, settingsPath+"/"+id), "api_key")
}

func bearer(key string) http.Header {
	return http.Header{"Authorization": {"Bearer " + key}}
}

func assertNoSecrets(t *testing.T, log *eventLog, key string) {
	t.Helper()

	for _, event := range log.all() {
		if strings.Contains(fmt.Sprintf("%+v", event), key) {
			t.Errorf("event contains the key: %+v", event)
		}
	}
}

// assertOneKeyEvent checks the single critical event of a GET that carried the settings key from the test address.
func assertOneKeyEvent(t *testing.T, log *eventLog, want utgard.Event) {
	t.Helper()

	events := log.critical()
	if len(events) != 1 {
		t.Fatalf("got %d critical events, want 1: %+v", len(events), events)
	}

	got := events[0]
	want.Signal, want.Critical, want.Method, want.Client = utgard.SignalDecoyKeyUsed, true, http.MethodGet, "192.0.2.1"
	want.Key = utgard.KeyOrigin{Decoy: settingsID, Window: got.Key.Window}
	want.Time, want.Operation = got.Time, got.Key.String()

	if got != want || got.Time.IsZero() || got.Key.Window == 0 {
		t.Fatalf("got event  %+v\nwant event %+v", got, want)
	}
}

func last(log *eventLog) utgard.Event {
	events := log.all()

	return events[len(events)-1]
}
