package utgard_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/bpradana/utgard"
)

const (
	jsonUTF8 = "application/json; charset=utf-8"
	listKey  = "items"
)

func TestListShapes(t *testing.T) {
	t.Parallel()

	source := &tableSource{records: []utgard.Record{{Fields: []utgard.Field{{Name: "created_at", Value: 1}}}}}

	for name, tc := range map[string]struct {
		profile utgard.HostProfile
		query   string
		want    string
	}{
		"default": {utgard.HostProfile{}, "", `{"data":[R],"page":1,"page_size":20,"total":1}`},
		"camel": {
			utgard.HostProfile{Casing: utgard.CamelCase},
			"?pageSize=5",
			`{"data":[R],"page":1,"pageSize":5,"total":1}`,
		},
		"bare": {utgard.HostProfile{List: utgard.ListShape{Bare: true}}, "", `[R]`},
		"nested": {
			utgard.HostProfile{List: utgard.ListShape{
				Data: "rows", Page: "meta.page", Size: "meta.per_page", Total: "count", SizeQuery: "per_page",
			}},
			"?per_page=7", `{"rows":[R],"count":1,"meta":{"page":1,"per_page":7}}`,
		},
	} {
		cfg := tableConfig(source)
		cfg.Profile = tc.profile
		body := do(newEngine(t, cfg).Middleware(unreachable(t)), http.MethodGet, "/api/things"+tc.query, nil).Body.String()
		got := regexp.MustCompile(`\{"id":"[^"]+","created(_at|At)":1\}`).ReplaceAllString(body, "R")

		if got != tc.want || strings.Contains(body, "createdAt") != (name == "camel") {
			t.Errorf("%s:\ngot  %s\nwant %s", name, body, tc.want)
		}
	}
}

func TestIntegerIDsAreJSONNumbers(t *testing.T) {
	t.Parallel()

	cfg := config()
	cfg.Profile.IDs = utgard.IDFormat{Style: utgard.IntegerIDs}
	handler := newEngine(t, cfg).Middleware(unreachable(t))
	body := do(handler, http.MethodGet, servicesPath, bearer(integerKey(t, handler))).Body.String()

	if !regexp.MustCompile(`^\{"data":\[\{"id":\d+,.*"owner_id":\d+,`).MatchString(body) {
		t.Fatalf("IDs are not numbers: %s", body)
	}
}

func TestErrorResponses(t *testing.T) {
	t.Parallel()

	cfg := config()
	cfg.Profile.Headers = map[string]string{"X-Frame-Options": "DENY"}
	cfg.Profile.Errors = map[int]utgard.ErrorResponse{
		http.StatusNotFound: {
			Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8"}, Body: "404 page not found\n",
		},
		http.StatusUnauthorized: {
			Headers: map[string]string{"WWW-Authenticate": "Bearer"}, Body: `{"message":"Sign in first"}`,
		},
	}
	handler := newEngine(t, cfg).Middleware(unreachable(t))
	missing := do(handler, http.MethodGet, usersPath+"/00000000-0000-0000-0000-000000000000", nil)
	locked := do(handler, http.MethodGet, servicesPath, nil)

	if missing.Body.String() != "404 page not found\n" ||
		missing.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
		missing.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("404: %v %q", missing.Header(), missing.Body)
	}

	if locked.Body.String() != `{"message":"Sign in first"}` || locked.Header().Get("WWW-Authenticate") != "Bearer" ||
		locked.Header().Get("Content-Type") != "application/json" {
		t.Errorf("401: %v %q", locked.Header(), locked.Body)
	}
}

func TestMediaTypes(t *testing.T) {
	t.Parallel()

	cfg := config()
	cfg.Profile.MediaTypes = []string{jsonUTF8, "application/vnd.api+json"}
	handler := newEngine(t, cfg).Middleware(unreachable(t))

	for accept, want := range map[string]string{
		"":                         jsonUTF8,
		"*/*":                      jsonUTF8,
		"text/html":                jsonUTF8,
		"application/vnd.api+json": "application/vnd.api+json",
	} {
		got := do(handler, http.MethodGet, usersPath, http.Header{"Accept": {accept}}).Header().Get("Content-Type")
		if got != want {
			t.Errorf("Accept %q: got %q, want %q", accept, got, want)
		}
	}
}

func TestProfileJSONRoundTrip(t *testing.T) {
	t.Parallel()

	want := `{"headers":{"X-Frame-Options":"DENY"},"errors":{"404":{"body":"{}"}},"list":{"data":"items"},` +
		`"casing":"camel","ids":{"style":"integer"}}`

	var profile utgard.HostProfile

	err := json.Unmarshal([]byte(want), &profile)
	if err != nil {
		t.Fatal(err)
	}

	got, err := json.Marshal(profile)
	if err != nil || string(got) != want {
		t.Fatalf("got %s, %v", got, err)
	}
}

func TestProfileRejects(t *testing.T) {
	t.Parallel()

	for name, profile := range map[string]utgard.HostProfile{
		"error status":   {Errors: map[int]utgard.ErrorResponse{200: {Body: "{}"}}},
		"error not JSON": {Errors: map[int]utgard.ErrorResponse{404: {Body: "nope"}}},
		"casing":         {Casing: "kebab"},
		"ID style":       {IDs: utgard.IDFormat{Style: "ulid"}},
		"ID prefix":      {IDs: utgard.IDFormat{Style: utgard.PrefixedIDs, Prefixes: map[string]string{usersKind: "a/b"}}},
		"media type":     {MediaTypes: []string{"text/html"}},
		"bad media type": {MediaTypes: []string{"application/"}},
		"bare envelope":  {List: utgard.ListShape{Bare: true, Data: listKey}},
		"no data name":   {List: utgard.ListShape{Total: "total"}},
		"deep name":      {List: utgard.ListShape{Data: listKey, Page: "a.b.c"}},
		"nested data":    {List: utgard.ListShape{Data: "a.b"}},
		"repeated name":  {List: utgard.ListShape{Data: listKey, Page: "n", Total: "n"}},
		"name and group": {List: utgard.ListShape{Data: listKey, Page: "n", Total: "n.total"}},
	} {
		cfg := config()
		cfg.Profile = profile

		_, err := utgard.New(cfg)
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestTree(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		cfg.Decoys[2] = utgard.Decoy{Path: "/internal", Kind: usersKind, ID: usersID, Tree: true}
		engine := newEngine(t, cfg)
		handler := engine.Middleware(unreachable(t))
		unknown := do(handler, http.MethodGet, "/internal/debug/vars", nil)
		impossible := do(handler, http.MethodGet, "/internal/00000000-0000-0000-0000-000000000000", nil)

		if unknown.Code != http.StatusNotFound || unknown.Body.String() != impossible.Body.String() {
			t.Errorf("unknown child: %d %s", unknown.Code, unknown.Body)
		}

		if events := log.with(""); len(events) != 2 || events[0].Decoy != usersID || events[0].Status != http.StatusNotFound {
			t.Errorf("unexpected events %+v", events)
		}

		if !strings.Contains(strings.Join(engine.Routes(), " "), "/internal/{path...}") {
			t.Errorf("Routes() = %q", engine.Routes())
		}
	})
}

// Encoded paths follow net/http, which matches the decoded path.
func TestEncodedPaths(t *testing.T) {
	t.Parallel()

	handler := newEngine(t, config()).Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	for path, want := range map[string]int{
		"/api/admin/%75sers":   http.StatusOK,
		"/api/admin%2fusers":   http.StatusTeapot,
		"/api/admin/users%2F":  http.StatusTeapot,
		"/api/admin/%2575sers": http.StatusTeapot,
		"/api/admin//users":    http.StatusTeapot,
	} {
		got := do(handler, http.MethodGet, path, nil)
		if got.Code != want {
			t.Errorf("%s: got %d, want %d", path, got.Code, want)
		}
	}
}

func integerKey(t *testing.T, handler http.Handler) string {
	t.Helper()

	var page struct {
		Data []struct {
			ID json.Number `json:"id"`
		} `json:"data"`
	}

	get(t, handler, settingsPath, nil, &page)

	return text(t, fetch(t, handler, settingsPath+"/"+page.Data[0].ID.String()), "api_key")
}
