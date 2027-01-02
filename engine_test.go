package utgard_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/decoykey"
)

const (
	settingsPath = "/api/admin/settings"
	servicesPath = "/api/admin/services"
	usersPath    = "/api/admin/users"
	realPath     = "/orders"
	usersKind    = "users"

	settingsID, servicesID, usersID = 1, 2, 3
)

func TestListAndRecordAgree(t *testing.T) {
	t.Parallel()

	handler := newEngine(t, config()).Middleware(unreachable(t))
	page := list(t, handler, usersPath, nil)

	if len(page.Data) != 20 || page.Total <= 20 || page.Page != 1 {
		t.Fatalf("got %d records on page %d of %d", len(page.Data), page.Page, page.Total)
	}

	first := page.Data[0]
	record := fetch(t, handler, usersPath+"/"+text(t, first, "id"))

	if record["email"] != first["email"] || record["id"] != first["id"] {
		t.Fatalf("list has %v, record has %v", first, record)
	}
}

func TestPaging(t *testing.T) {
	t.Parallel()

	handler := newEngine(t, config()).Middleware(unreachable(t))
	all := list(t, handler, usersPath+"?page_size=40", nil)
	second := list(t, handler, usersPath+"?page=2&page_size=20", nil)

	if second.Page != 2 || second.Data[0]["id"] != all.Data[20]["id"] {
		t.Fatalf("page 2 starts at %v, want %v", second.Data[0]["id"], all.Data[20]["id"])
	}

	for _, query := range []string{"?page=0", "?page=-1", "?page=x", "?page_size=0", "?page_size=100000"} {
		page := list(t, handler, usersPath+query, nil)
		if page.Page != 1 || len(page.Data) == 0 || len(page.Data) > 100 {
			t.Errorf("%s: page %d with %d records", query, page.Page, len(page.Data))
		}
	}
}

func TestPageBeyondTheEndIsEmpty(t *testing.T) {
	t.Parallel()

	handler := newEngine(t, config()).Middleware(unreachable(t))

	// Without an overflow check, (2^58 + 1 - 1) * 64 wraps to the first record.
	beyond := do(handler, http.MethodGet, usersPath+"?page=288230376151711745&page_size=64", nil)
	if beyond.Code != http.StatusOK || !strings.Contains(beyond.Body.String(), `"data":[]`) {
		t.Fatalf("page beyond the end: %d %s", beyond.Code, beyond.Body)
	}
}

func TestUnknownRecordsLookTheSame(t *testing.T) {
	t.Parallel()

	handler := newEngine(t, config()).Middleware(unreachable(t))
	setting := text(t, list(t, handler, settingsPath, nil).Data[0], "id")
	want := do(handler, http.MethodGet, usersPath+"/00000000-0000-0000-0000-000000000000", nil)

	if want.Code != http.StatusNotFound || want.Body.Len() == 0 {
		t.Fatalf("impossible ID: %d %q", want.Code, want.Body)
	}

	for _, id := range []string{setting, "9b2f1a52-44f0-4b8e-9d0c-5f7f4a3b2c1d"} {
		got := do(handler, http.MethodGet, usersPath+"/"+id, nil)
		if got.Code != want.Code || got.Body.String() != want.Body.String() {
			t.Errorf("ID %q: %d %q", id, got.Code, got.Body)
		}
	}
}

func TestRealRoutesBelowADecoyStillWork(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		handler := newEngine(t, cfg).Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		}))

		for _, path := range []string{"/login", "/", "/9b2f1a52", "/a/b"} {
			got := do(handler, http.MethodPost, usersPath+path, nil)
			if got.Code != http.StatusTeapot {
				t.Errorf("%s: the decoy returned %d", path, got.Code)
			}
		}

		if len(log.all()) != 0 {
			t.Errorf("real routes raised %+v", log.all())
		}
	})
}

func TestEachRecordShowsItsOwnKey(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		handler := newEngine(t, cfg).Middleware(unreachable(t))
		settings := list(t, handler, settingsPath, nil)
		keys := map[string]bool{}

		for index, setting := range settings.Data {
			key := text(t, fetch(t, handler, settingsPath+"/"+text(t, setting, "id")), "api_key")
			keys[key] = true

			list(t, handler, servicesPath, bearer(key))

			used := log.with(utgard.SignalDecoyKeyUsed)
			if got := used[len(used)-1].Key.Record; got != uint32(index) {
				t.Errorf("the key of record %d is reported as record %d", index, got)
			}
		}

		if len(keys) != settings.Total {
			t.Errorf("%d records show %d different keys", settings.Total, len(keys))
		}
	})
}

func TestListShowsNoKey(t *testing.T) {
	t.Parallel()

	body := do(newEngine(t, config()).Middleware(unreachable(t)), http.MethodGet, settingsPath, nil).Body.String()
	if strings.Contains(body, "api_key") || strings.Contains(body, "_live_") {
		t.Fatalf("the list shows a key: %s", body)
	}
}

func TestKeyStyle(t *testing.T) {
	t.Parallel()

	style := regexp.MustCompile(`^([b-df-hj-np-tv-z]{3}_live_)[0-9A-Za-z]{22}$`)
	first := style.FindStringSubmatch(leakedKey(t, newEngine(t, config()).Middleware(unreachable(t))))

	cfg := config()
	cfg.Secret = bytes.Repeat([]byte{9}, 32)
	second := style.FindStringSubmatch(leakedKey(t, newEngine(t, cfg).Middleware(unreachable(t))))

	if first == nil || second == nil || first[1] == second[1] {
		t.Fatalf("unexpected key styles %q and %q", first, second)
	}

	cfg.Profile.KeyPrefix = "acme-test-"

	custom := leakedKey(t, newEngine(t, cfg).Middleware(unreachable(t)))
	if !strings.HasPrefix(custom, "acme-test-") || len(custom) != len("acme-test-")+22 {
		t.Fatalf("unexpected key %q", custom)
	}
}

func TestKeyFromTheFutureIsIgnored(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		handler := newEngine(t, cfg).Middleware(http.NotFoundHandler())

		codec, err := decoykey.New(cfg.Secret)
		if err != nil {
			t.Fatal(err)
		}

		window := decoykey.Window(time.Now())

		for ahead, want := range []int{1, 1, 0} {
			log.reset()

			do(handler, http.MethodGet, realPath, bearer(codec.Encode(decoykey.Key{Decoy: 1, Window: window + uint32(ahead)})))

			if len(log.all()) != want {
				t.Errorf("a key %d windows ahead raised %d events", ahead, len(log.all()))
			}
		}
	})
}

func TestIndexBeyondCountIsNotFound(t *testing.T) {
	t.Parallel()

	source := &tableSource{records: []utgard.Record{{}, {}}}
	cfg := tableConfig(source)
	engine := newEngine(t, cfg)
	handler := engine.Middleware(unreachable(t))
	last := text(t, list(t, handler, "/api/things", nil).Data[1], "id")

	source.hidden = 1

	got := do(handler, http.MethodGet, "/api/things/"+last, nil)
	if got.Code != http.StatusNotFound {
		t.Fatalf("got %d %s", got.Code, got.Body)
	}
}

func TestMethods(t *testing.T) {
	t.Parallel()

	handler := newEngine(t, config()).Middleware(unreachable(t))

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		got := do(handler, method, usersPath, nil)
		if got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("%s: %d, Allow %q", method, got.Code, got.Header().Get("Allow"))
		}
	}

	get, head := do(handler, http.MethodGet, usersPath, nil), do(handler, http.MethodHead, usersPath, nil)
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatalf("HEAD: %d with %d bytes", head.Code, head.Body.Len())
	}

	if head.Header().Get("Content-Length") != get.Header().Get("Content-Length") {
		t.Fatalf("HEAD and GET lengths differ: %v, %v", head.Header(), get.Header())
	}
}

func TestKeyChain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		handler := newEngine(t, cfg).Middleware(unreachable(t))

		locked := do(handler, http.MethodGet, servicesPath, nil)
		if locked.Code != http.StatusUnauthorized {
			t.Fatalf("locked decoy returned %d", locked.Code)
		}

		key := leakedKey(t, handler)
		if len(log.critical()) != 0 {
			t.Fatalf("reading the key raised %v", log.critical())
		}

		if len(list(t, handler, servicesPath, bearer(key)).Data) == 0 {
			t.Fatal("the key did not unlock any record")
		}

		assertOneKeyEvent(t, log, utgard.Event{Decoy: servicesID, Kind: "services", Status: http.StatusOK})
		assertNoSecrets(t, log, key)
	})
}

func TestKeyForAnotherDecoyDoesNotUnlock(t *testing.T) {
	t.Parallel()

	cfg := config()
	cfg.Decoys = append(cfg.Decoys, utgard.Decoy{Path: "/internal/events", Kind: "audit_events", ID: 4})
	cfg.Decoys[3].Requires = usersID
	cfg.Decoys[2].Issues = true
	handler := newEngine(t, cfg).Middleware(unreachable(t))

	got := do(handler, http.MethodGet, "/internal/events", bearer(leakedKey(t, handler)))
	if got.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", got.Code)
	}
}

func TestRealRouteRejectsTheKey(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log

		calls := 0
		host := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++

			if r.Header.Get("Authorization") != "Bearer real-token" {
				http.Error(w, "host says no", http.StatusForbidden)
			}
		})
		handler := newEngine(t, cfg).Middleware(host)
		key := leakedKey(t, handler)

		got := do(handler, http.MethodGet, realPath, bearer(key))
		if got.Code != http.StatusForbidden || got.Body.String() != "host says no\n" || calls != 1 {
			t.Fatalf("host ran %d times and returned %d %q", calls, got.Code, got.Body)
		}

		assertOneKeyEvent(t, log, utgard.Event{})
	})
}

func TestKeyWindows(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		handler := newEngine(t, cfg).Middleware(unreachable(t))
		key := leakedKey(t, handler)

		for _, want := range []int{http.StatusOK, http.StatusOK, http.StatusUnauthorized} {
			got := do(handler, http.MethodGet, servicesPath, bearer(key))
			if got.Code != want {
				t.Errorf("at %v: got %d, want %d", time.Now(), got.Code, want)
			}

			time.Sleep(30 * 24 * time.Hour)
		}

		if len(log.critical()) != 3 {
			t.Errorf("got %d critical events, want one per use", len(log.critical()))
		}
	})
}

func TestKeyLocations(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		cfg.Profile = utgard.HostProfile{KeyQuery: []string{"access_key"}}
		handler := newEngine(t, cfg).Middleware(http.NotFoundHandler())

		key := leakedKey(t, handler)

		basic := httptest.NewRequestWithContext(t.Context(), http.MethodGet, realPath, nil)
		basic.SetBasicAuth(key, "")

		for name, tc := range map[string]struct {
			path   string
			header http.Header
			found  bool
		}{
			"bearer":    {realPath, bearer(key), true},
			"raw":       {realPath, http.Header{"Authorization": {key}}, true},
			"basic":     {realPath, basic.Header, true},
			"second":    {realPath, http.Header{"Authorization": {"Bearer x", "Bearer " + key}}, true},
			"x-api-key": {realPath, http.Header{"X-Api-Key": {key}}, true},
			"api-key":   {realPath, http.Header{"Api-Key": {key}}, true},
			"query":     {realPath + "?access_key=" + key, nil, true},
			"other":     {realPath + "?token=" + key, nil, false},
			"no prefix": {realPath, bearer(key[len(key)-22:]), true},
			"oversized": {realPath, bearer(strings.Repeat(" ", 4096) + key), false},
		} {
			log.reset()

			do(handler, http.MethodGet, tc.path, tc.header)
			assertNoSecrets(t, log, key)

			if found := len(log.critical()) > 0; found != tc.found {
				t.Errorf("%s: alert is %v, want %v", name, found, tc.found)
			}
		}
	})
}

func TestRecordRendering(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	source := &tableSource{records: []utgard.Record{{Fields: []utgard.Field{
		{Name: "zulu", Value: "a\"b"},
		{Name: "alpha", Value: 7},
		{Name: "none", Value: nil},
		{Name: "at", Value: at},
		{Name: "parent", Value: utgard.Ref{Kind: "things", Index: 0}},
		{Name: "tags", Value: []any{"x", true, 1.5}},
	}}}}
	handler := newEngine(t, tableConfig(source)).Middleware(unreachable(t))
	id := text(t, list(t, handler, "/api/things", nil).Data[0], "id")
	got := do(handler, http.MethodGet, "/api/things/"+id, nil).Body.String()
	want := `{"id":"` + id + `","zulu":"a\"b","alpha":7,"none":null,"at":"2026-03-04T05:06:07Z","parent":"` + id +
		`","tags":["x",true,1.5]}`

	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestOwnedFailuresAreNotFound(t *testing.T) {
	t.Parallel()

	for name, source := range map[string]*tableSource{
		"error":       {records: []utgard.Record{{}}, err: errBroken},
		"panic":       {records: []utgard.Record{{}}, panics: true},
		"unsupported": {records: []utgard.Record{{Fields: []utgard.Field{{Name: "x", Value: struct{}{}}}}}},
	} {
		handler := newEngine(t, tableConfig(source)).Middleware(unreachable(t))

		got := do(handler, http.MethodGet, "/api/things", nil)
		if got.Code != http.StatusNotFound || !json.Valid(got.Body.Bytes()) {
			t.Errorf("%s: %d %q", name, got.Code, got.Body)
		}
	}
}

func TestPanicsDoNotReachTheHost(t *testing.T) {
	t.Parallel()

	key := leakedKey(t, newEngine(t, config()).Middleware(unreachable(t)))

	for name, change := range map[string]func(*utgard.Config){
		"observer": func(c *utgard.Config) {
			c.Observer = utgard.ObserverFunc(func(context.Context, utgard.Event) { panic("observer") })
		},
		"identify": func(c *utgard.Config) { c.Identify = func(*http.Request) string { panic("identify") } },
	} {
		cfg := config()
		change(&cfg)

		calls := 0
		handler := newEngine(t, cfg).Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls++

			w.WriteHeader(http.StatusTeapot)
		}))

		got := do(handler, http.MethodGet, realPath, bearer(key))
		if got.Code != http.StatusTeapot || calls != 1 {
			t.Errorf("%s: host ran %d times and returned %d", name, calls, got.Code)
		}

		got = do(handler, http.MethodGet, servicesPath, bearer(key))
		if got.Code != http.StatusOK || calls != 1 {
			t.Errorf("%s: decoy returned %d", name, got.Code)
		}
	}
}

func TestPanicBeforeMatchingRunsTheHostOnce(t *testing.T) {
	t.Parallel()

	calls := 0
	handler := newEngine(t, config()).Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, usersPath, nil)
	request.URL = nil // Matching dereferences the URL.

	handler.ServeHTTP(httptest.NewRecorder(), request)

	if calls != 1 {
		t.Fatalf("the host ran %d times", calls)
	}
}

type brokenWriter struct {
	*httptest.ResponseRecorder
}

func (brokenWriter) Write([]byte) (int, error) {
	return 0, errBroken
}

func TestFailedWriteDoesNotReachTheHost(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, usersPath, nil)
	newEngine(t, config()).Middleware(unreachable(t)).ServeHTTP(brokenWriter{httptest.NewRecorder()}, request)
}

func TestHostPanicIsNotSwallowed(t *testing.T) {
	t.Parallel()

	defer func() {
		err, ok := recover().(error)
		if !ok || !errors.Is(err, http.ErrAbortHandler) {
			t.Errorf("the host panic became %v", err)
		}
	}()

	handler := newEngine(t, config()).Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	do(handler, http.MethodGet, realPath, nil)
}

// A group of locked decoys needs a key that a visitor can reach from an open decoy.
func TestNewRejectsUnreachableDecoys(t *testing.T) {
	t.Parallel()

	decoy := func(id, requires uint16) utgard.Decoy {
		return utgard.Decoy{Path: fmt.Sprintf("/%d", id), Kind: usersKind, ID: id, Requires: requires, Issues: true}
	}

	for name, tc := range map[string]struct {
		decoys      []utgard.Decoy
		unreachable []string
	}{
		"chain":                {[]utgard.Decoy{decoy(3, 2), decoy(2, 1), decoy(1, 0)}, nil},
		"cycle of two":         {[]utgard.Decoy{decoy(1, 2), decoy(2, 1)}, []string{"/1", "/2"}},
		"cycle of three":       {[]utgard.Decoy{decoy(1, 2), decoy(2, 3), decoy(3, 1)}, []string{"/1", "/2", "/3"}},
		"behind a cycle":       {[]utgard.Decoy{decoy(1, 2), decoy(2, 1), decoy(3, 1)}, []string{"/1", "/2", "/3"}},
		"cycle beside a chain": {[]utgard.Decoy{decoy(4, 0), decoy(5, 4), decoy(1, 2), decoy(2, 1)}, []string{"/1", "/2"}},
	} {
		cfg := config()
		cfg.Decoys = tc.decoys

		_, err := utgard.New(cfg)
		if (err == nil) != (tc.unreachable == nil) {
			t.Errorf("%s: %v", name, err)

			continue
		}

		for _, decoy := range tc.decoys {
			assertNames(t, name, err, decoy.Path, slices.Contains(tc.unreachable, decoy.Path))
		}
	}
}

// assertNames checks whether an error names a path.
func assertNames(t *testing.T, name string, err error, path string, want bool) {
	t.Helper()

	if got := err != nil && strings.Contains(err.Error(), path); got != want {
		t.Errorf("%s: %s is named: %v, want %v, in %v", name, path, got, want, err)
	}
}

func TestNewRejects(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*utgard.Config){
		"short secret":      func(c *utgard.Config) { c.Secret = c.Secret[:31] },
		"short old secret":  func(c *utgard.Config) { c.PreviousSecrets = [][]byte{{1}} },
		"no decoys":         func(c *utgard.Config) { c.Decoys = nil },
		"zero ID":           func(c *utgard.Config) { c.Decoys[0].ID = 0 },
		"repeated ID":       func(c *utgard.Config) { c.Decoys[0].ID = usersID },
		"repeated path":     func(c *utgard.Config) { c.Decoys[0].Path = usersPath },
		"unknown kind":      func(c *utgard.Config) { c.Decoys[0].Kind = "invoices" },
		"requires unknown":  func(c *utgard.Config) { c.Decoys[1].Requires = 99 },
		"requires no issue": func(c *utgard.Config) { c.Decoys[1].Requires = usersID },
		"requires itself":   func(c *utgard.Config) { c.Decoys[0].Requires = settingsID },
	} {
		cfg := config()
		change(&cfg)

		_, err := utgard.New(cfg)
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestRoutesAndWarnings(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		cfg := config()
		engine := newEngine(t, cfg)
		want := []string{
			servicesPath, servicesPath + "/{id}", settingsPath, settingsPath + "/{id}", usersPath, usersPath + "/{id}",
		}

		if !slices.Equal(engine.Routes(), want) {
			t.Errorf("Routes() = %q", engine.Routes())
		}

		if len(engine.Warnings()) != 2 {
			t.Errorf("want warnings for the profile and the observer, got %q", engine.Warnings())
		}

		cfg.Observer = &eventLog{}
		cfg.Profile.KeyPrefix = "acme_"

		if warnings := newEngine(t, cfg).Warnings(); len(warnings) != 0 {
			t.Errorf("unexpected warnings %q", warnings)
		}
	})
}

func TestReplicasAgreeAndSecretsRotate(t *testing.T) {
	t.Parallel()

	first := newEngine(t, config()).Middleware(unreachable(t))
	second := newEngine(t, config()).Middleware(unreachable(t))
	body := do(first, http.MethodGet, usersPath, nil).Body.String()

	if body != do(second, http.MethodGet, usersPath, nil).Body.String() || leakedKey(t, first) != leakedKey(t, second) {
		t.Fatal("replicas with one secret differ")
	}

	cfg := config()
	cfg.PreviousSecrets = [][]byte{cfg.Secret}
	cfg.Secret = bytes.Repeat([]byte{9}, 32)
	rotated := newEngine(t, cfg).Middleware(unreachable(t))
	id := text(t, list(t, first, usersPath, nil).Data[0], "id")

	if fetch(t, rotated, usersPath+"/"+id)["id"] == id {
		t.Error("a rotated engine still writes the old ID")
	}

	if got := do(rotated, http.MethodGet, servicesPath, bearer(leakedKey(t, first))); got.Code != http.StatusOK {
		t.Errorf("a key from the previous secret returned %d", got.Code)
	}
}

func TestDefaultClientGroupsIPv6Networks(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		handler := newEngine(t, cfg).Middleware(unreachable(t))

		for address, want := range map[string]string{
			"198.51.100.7:1234":          "198.51.100.7",
			"[::ffff:198.51.100.7]:1234": "198.51.100.7",
			"[2001:db8:1:2:3:4:5:6]:1":   "2001:db8:1:2::/64",
			"garbage":                    "",
		} {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, usersPath, nil)
			request.RemoteAddr = address
			handler.ServeHTTP(httptest.NewRecorder(), request)

			if got := last(log).Client; got != want {
				t.Errorf("%s: client is %q, want %q", address, got, want)
			}
		}
	})
}

//nolint:paralleltest // testing.AllocsPerRun forbids parallel tests.
func TestRealRequestsDoNotAllocate(t *testing.T) {
	handler := newEngine(t, config()).Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, realPath+"/1?page=2", nil)
	writer := httptest.NewRecorder()

	allocs := testing.AllocsPerRun(1000, func() { handler.ServeHTTP(writer, request) })
	if allocs != 0 {
		t.Fatalf("a real request allocated %v times", allocs)
	}
}

func BenchmarkRealRequest(b *testing.B) {
	engine, err := utgard.New(config())
	if err != nil {
		b.Fatal(err)
	}

	handler := engine.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	for name, header := range map[string]http.Header{
		"anonymous": nil,
		"session":   bearer("0123456789abcdef0123456789abcdef"),
		"lookalike": bearer("5BCSotavtKkxRzPlCZIQ56"),
	} {
		b.Run(name, func(b *testing.B) {
			request := httptest.NewRequestWithContext(b.Context(), http.MethodGet, realPath, nil)
			request.Header = header
			writer := httptest.NewRecorder()

			b.ReportAllocs()

			for b.Loop() {
				handler.ServeHTTP(writer, request)
			}
		})
	}
}

// BenchmarkDecoy measures the fictional answers without a network.
func BenchmarkDecoy(b *testing.B) {
	engine, err := utgard.New(config())
	if err != nil {
		b.Fatal(err)
	}

	handler := engine.Middleware(http.NotFoundHandler())
	id := firstID(b, handler)

	for name, path := range map[string]string{
		"list":   settingsPath,
		"record": settingsPath + "/" + id,
	} {
		b.Run(name, func(b *testing.B) {
			request := httptest.NewRequestWithContext(b.Context(), http.MethodGet, path, nil)

			b.ReportAllocs()

			for b.Loop() {
				handler.ServeHTTP(httptest.NewRecorder(), request)
			}
		})
	}
}

func firstID(b *testing.B, handler http.Handler) string {
	b.Helper()

	var found page

	err := json.Unmarshal(do(handler, http.MethodGet, settingsPath, nil).Body.Bytes(), &found)
	if err != nil {
		b.Fatal(err)
	}

	return fmt.Sprint(found.Data[0]["id"])
}
