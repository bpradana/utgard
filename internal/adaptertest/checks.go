package adaptertest

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bpradana/utgard"
)

type request struct {
	method, path, client, key, body string
}

type reply struct {
	status int
	header http.Header
	body   string
}

// browser keeps one connection open, as real clients do.
type browser struct {
	client *http.Client
	url    string
}

func newBrowser(t *testing.T, url string) browser {
	t.Helper()

	transport := &http.Transport{DisableCompression: true, MaxConnsPerHost: 1}
	t.Cleanup(transport.CloseIdleConnections)

	return browser{client: &http.Client{Transport: transport, Timeout: patience}, url: url}
}

func (b browser) send(t *testing.T, sent request) reply {
	t.Helper()

	r, err := http.NewRequestWithContext(t.Context(), sent.method, b.url+sent.path, strings.NewReader(sent.body))
	if err != nil {
		t.Fatal(err)
	}

	for part := range strings.SplitSeq(cmp.Or(sent.client, visitor), "+") {
		r.Header.Add(clientHeader, part)
	}

	if sent.key != "" {
		r.Header.Set("Authorization", "Bearer "+sent.key)
	}

	response, err := b.client.Do(r)
	if err != nil {
		t.Fatalf("%s %s: %v", sent.method, sent.path, err)
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	err = response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}

	response.Header.Del("Date")

	return reply{status: response.StatusCode, header: response.Header, body: string(body)}
}

// firstRecord returns the path of the first settings record.
func (b browser) firstRecord(t *testing.T) string {
	t.Helper()

	var page struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}

	err := json.Unmarshal([]byte(b.send(t, request{method: http.MethodGet, path: settingsPath}).body), &page)
	if err != nil || len(page.Data) == 0 {
		t.Fatalf("no settings: %v", err)
	}

	return settingsPath + "/" + page.Data[0].ID
}

// leak reads a settings record and returns its path and the key it shows.
func (b browser) leak(t *testing.T) (string, string) {
	t.Helper()

	var record map[string]any

	path := b.firstRecord(t)

	err := json.Unmarshal([]byte(b.send(t, request{method: http.MethodGet, path: path}).body), &record)
	if err != nil {
		t.Fatal(err)
	}

	key, ok := record["api_key"].(string)
	if !ok {
		t.Fatalf("%s shows no key", path)
	}

	return path, key
}

// checkResponses compares every kind of decoy response with the net/http middleware, including all headers.
func checkResponses(t *testing.T, start Start) {
	t.Helper()

	host := newHost(t, config())
	want, got := newBrowser(t, Reference(t, host)), newBrowser(t, start(t, host))
	record, key := want.leak(t)
	missing := record[:len(record)-1] + string("01"[(record[len(record)-1]&1)^1])

	for _, sent := range []request{
		{method: http.MethodGet, path: settingsPath},
		{method: http.MethodGet, path: settingsPath + "?page=2&page_size=1"},
		{method: http.MethodHead, path: settingsPath},
		{method: http.MethodPost, path: settingsPath, body: "{}"},
		{method: http.MethodGet, path: record},
		{method: http.MethodHead, path: record},
		{method: http.MethodGet, path: missing},
		{method: http.MethodHead, path: missing},
		{method: http.MethodGet, path: servicesPath},
		{method: http.MethodGet, path: servicesPath, key: key},
		{method: http.MethodGet, path: servicesPath + "?api_key=" + key},
		{method: http.MethodGet, path: strings.Replace(settingsPath, "admin", "%61dmin", 1)},
	} {
		t.Run(sent.method+" "+sent.path, func(t *testing.T) {
			reference, actual := want.send(t, sent), got.send(t, sent)
			if !reflect.DeepEqual(actual, reference) {
				t.Errorf("got  %+v\nwant %+v", actual, reference)
			}
		})
	}

	if calls := host.calls.Load(); calls != 0 {
		t.Errorf("%d decoy requests reached the host", calls)
	}
}

// checkEnvelopes compares lists and records that the profile and a decoy wrap in constant fields.
func checkEnvelopes(t *testing.T, start Start) {
	t.Helper()

	cfg := config()
	cfg.Profile.Envelope = utgard.Envelope{Fields: json.RawMessage(`{"code":200}`), Record: "data"}
	cfg.Decoys[0].EnvelopeFields = json.RawMessage(`{"code":200,"entity":"settings"}`)
	host := newHost(t, cfg)
	want, got := newBrowser(t, Reference(t, host)), newBrowser(t, start(t, host))

	for _, path := range []string{settingsPath, want.firstRecord(t)} {
		full, head := request{method: http.MethodGet, path: path}, request{method: http.MethodHead, path: path}
		reference, actual := want.send(t, full), got.send(t, full)

		if !reflect.DeepEqual(actual, reference) || !reflect.DeepEqual(got.send(t, head), want.send(t, head)) {
			t.Errorf("%s:\ngot  %+v\nwant %+v", path, actual, reference)
		}

		if !strings.HasPrefix(actual.body, `{"code":200,"entity":"settings","data":`) {
			t.Errorf("%s has no envelope: %s", path, actual.body)
		}
	}
}

// checkHost compares what the host application answers.
func checkHost(t *testing.T, start Start) {
	t.Helper()

	host := newHost(t, config())
	visit := newBrowser(t, start(t, host))
	body := strings.Repeat("payload ", 4096)

	for sent, want := range map[request]reply{
		{method: http.MethodGet, path: RealPath}:              {status: http.StatusOK, body: "real"},
		{method: http.MethodPost, path: RealPath, body: body}: {status: http.StatusOK, body: body},
		{method: http.MethodGet, path: ChildPath}:             {status: http.StatusOK, body: "child"},
	} {
		got := visit.send(t, sent)
		if got.status != want.status || got.body != want.body {
			t.Errorf("%s %s: %d, %d bytes", sent.method, sent.path, got.status, len(got.body))
		}

		checkUntouched(t, sent.path, got)
	}

	for path, want := range map[string]int{FailingPath: http.StatusTeapot, "/unknown": http.StatusNotFound} {
		got := visit.send(t, request{method: http.MethodGet, path: path})
		if got.status != want {
			t.Errorf("%s: %d, want %d", path, got.status, want)
		}

		checkUntouched(t, path, got)
	}

	const handled = 4 // No handler serves /unknown.
	if calls := host.calls.Load(); calls != handled {
		t.Errorf("%d requests reached the host %d times", handled, calls)
	}
}

func checkUntouched(t *testing.T, path string, got reply) {
	t.Helper()

	if got.header.Get(HostHeader) != "1" || got.header.Get("X-Api-Version") != "" {
		t.Errorf("%s has the headers %v", path, got.header)
	}
}

func checkRealRouteKey(t *testing.T, start Start) {
	t.Helper()

	log := &eventLog{}
	cfg := config()
	cfg.Observer = log
	host := newHost(t, cfg)
	visit := newBrowser(t, start(t, host))
	_, key := visit.leak(t)

	got := visit.send(t, request{method: http.MethodGet, path: RealPath, key: key})
	if got.status != http.StatusOK || got.body != "real" {
		t.Errorf("the host answered %d %q", got.status, got.body)
	}

	for _, event := range log.flush(t, host.Engine) {
		if event.Signal == utgard.SignalDecoyKeyUsed && event.Critical && event.Decoy == 0 && event.Key.Decoy == settingsID {
			return
		}
	}

	t.Error("no event for a decoy key on a real route")
}

func checkRefusal(t *testing.T, start Start) {
	t.Helper()

	cfg := config()
	cfg.Decide = func(_ context.Context, event utgard.Event) utgard.Decision {
		if !event.Critical {
			return utgard.Decision{}
		}

		return utgard.Decision{Action: utgard.Block, Until: time.Now().Add(time.Hour)}
	}
	host := newHost(t, cfg)
	visit := newBrowser(t, start(t, host))
	_, key := visit.leak(t)
	attack := request{method: http.MethodGet, path: RealPath, key: key, client: "attacker"}

	visit.send(t, attack)

	attack.key = ""

	// The decision is made outside the request.
	for deadline := time.Now().Add(patience); visit.send(t, attack).status != http.StatusForbidden; {
		if time.Now().After(deadline) {
			t.Fatal("the client was not refused")
		}

		time.Sleep(time.Millisecond)
	}

	before := host.calls.Load()

	visit.send(t, attack)

	if host.calls.Load() != before {
		t.Error("a refused request reached the host")
	}

	if got := visit.send(t, request{method: http.MethodGet, path: RealPath}); got.status != http.StatusOK {
		t.Errorf("another client got %d", got.status)
	}
}

func checkTrap(t *testing.T, start Start) {
	t.Helper()

	visit := newBrowser(t, start(t, newHost(t, config())))

	got := visit.send(t, request{method: http.MethodPost, path: trapPath, body: "moves"})
	if got.status != http.StatusAccepted || got.body != "moves" || len(got.header.Values("Set-Cookie")) != 2 {
		t.Errorf("the trap answered %+v", got)
	}
}

// checkEvents holds the first event while more requests use the same connection. A framework that reuses the memory
// of a request would change the queued events.
func checkEvents(t *testing.T, start Start) {
	t.Helper()

	log := &eventLog{}
	release := make(chan struct{})
	cfg := config()
	cfg.Observer = utgard.ObserverFunc(func(ctx context.Context, event utgard.Event) {
		<-release
		log.Observe(ctx, event)
	})
	host := newHost(t, cfg)
	visit := newBrowser(t, start(t, host))
	methods := []string{http.MethodGet, http.MethodDelete, http.MethodPost, http.MethodPut}
	want := map[string]bool{}

	for number := range 40 {
		// Joining repeated headers copies them, so a single header is the harder case. The suite sends both.
		client := fmt.Sprintf("client-%02d", number)
		if number >= 20 { //nolint:mnd // Half of the requests.
			client += "+proxy"
		}

		sent := request{method: methods[number%len(methods)], path: settingsPath, client: client}
		want[sent.client+" "+sent.method] = true

		visit.send(t, sent)
	}

	close(release)

	got := map[string]bool{}
	for _, event := range log.flush(t, host.Engine) {
		got[event.Client+" "+event.Method] = true
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("events %v\nwant %v", got, want)
	}
}
