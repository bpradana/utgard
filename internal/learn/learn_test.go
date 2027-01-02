package learn_test

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/learn"
)

const listSample = `HTTP/2 200
content-type: application/json; charset=utf-8
x-content-type-options: nosniff
x-frame-options: SAMEORIGIN
cache-control: no-store
x-request-id: SECRETrequest
set-cookie: session=SECRETcookie
server: SECRETserver

{"items":[{"id":4821,"fullName":"SECRETname","createdAt":"SECRETdate"}],"meta":{"page":1,"perPage":7,"total":9377}}`

const missingSample = "HTTP/1.1 404 Not Found\r\nContent-Type: application/json\r\n\r\n" +
	`{"error":{"code":"SECRETcode","message":"SECRET message","status":404,"trace":81345,` +
	`"retry":true,"args":["SECRETarg","x"],"hint":null}}`

const lockedSample = `HTTP/1.1 401 Unauthorized
Content-Type: text/plain; charset=utf-8
WWW-Authenticate: Bearer realm="SECRETrealm"

SECRET please sign in
`

func TestProfile(t *testing.T) {
	t.Parallel()

	got, notes, err := learn.Profile(samples(t, listSample, missingSample, lockedSample), false)
	if err != nil {
		t.Fatal(err)
	}

	want := utgard.HostProfile{
		Headers: map[string]string{
			"X-Content-Type-Options": "nosniff", "X-Frame-Options": "SAMEORIGIN", "Cache-Control": "no-store",
		},
		Errors: map[int]utgard.ErrorResponse{
			404: {
				Headers: map[string]string{"Content-Type": "application/json"},
				Body: `{"error":{"code":"not_found","message":"Not Found","status":404,"trace":0,"retry":false,` +
					`"args":["not_found"],"hint":null}}`,
			},
			401: {
				Headers: map[string]string{"Content-Type": "text/plain; charset=utf-8", "WWW-Authenticate": "Bearer"},
				Body:    "Unauthorized\n",
			},
		},
		List: utgard.ListShape{
			Data: "items", Page: "meta.page", Size: "meta.perPage", Total: "meta.total",
			PageQuery: "page", SizeQuery: "perPage",
		},
		Casing:     utgard.CamelCase,
		IDs:        utgard.IDFormat{Style: utgard.IntegerIDs},
		MediaTypes: []string{"application/json; charset=utf-8"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}

	joined := strings.Join(notes, "\n")
	if !strings.Contains(joined, "X-Request-Id") || !strings.Contains(joined, "Server") {
		t.Errorf("no note about skipped headers: %q", notes)
	}
}

func TestNoCapturedValueIsSaved(t *testing.T) {
	t.Parallel()

	profile, notes, err := learn.Profile(samples(t, listSample, missingSample, lockedSample), false)
	if err != nil {
		t.Fatal(err)
	}

	saved, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}

	output := string(saved) + strings.Join(notes, "\n")
	for _, value := range []string{"SECRET", "4821", "9377", "81345", "please"} {
		if strings.Contains(output, value) {
			t.Errorf("%q from a sample is in the output: %s", value, output)
		}
	}
}

func TestShapes(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		body string
		want utgard.HostProfile
	}{
		"bare UUID": {
			`[{"id":"253b8de7-5728-42b4-8e43-bfe0b20ce4ed","created_at":1}]`,
			utgard.HostProfile{
				List: utgard.ListShape{Bare: true}, Casing: utgard.SnakeCase, IDs: utgard.IDFormat{Style: utgard.UUIDs},
			},
		},
		"prefixed": {
			`{"data":[{"id":"cus_Nffrf3","x":1}],"total_count":1}`,
			utgard.HostProfile{
				List: utgard.ListShape{Data: dataName, Total: "total_count"}, IDs: utgard.IDFormat{Style: utgard.PrefixedIDs},
			},
		},
		"single record": {
			`{"id":"253b8de7-5728-42b4-8e43-bfe0b20ce4ed","tags":["a"],"createdAt":1}`,
			utgard.HostProfile{Casing: utgard.CamelCase, IDs: utgard.IDFormat{Style: utgard.UUIDs}},
		},
	} {
		got, _, err := learn.Profile(samples(t, "HTTP/1.1 200 OK\nContent-Type: application/json\n\n"+tc.body), false)
		if err != nil {
			t.Fatal(err)
		}

		tc.want.MediaTypes = []string{"application/json"}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\ngot  %+v\nwant %+v", name, got, tc.want)
		}
	}
}

func TestParseRejects(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"", "{}", "HTTP/1.1", "HTTP/1.1 abc OK\n\n", "HTTP/1.1 200 OK\nbroken header\n\n"} {
		_, err := learn.Parse([]byte(text))
		if err == nil {
			t.Errorf("%q was accepted", text)
		}
	}

	_, _, err := learn.Profile(nil, false)
	if err == nil {
		t.Error("no samples were accepted")
	}
}

// Any sample that parses must give a profile that the engine accepts.
// Names can be data too, as in an error that is grouped by user.
const (
	dynamicError = "HTTP/1.1 404 Not Found\nContent-Type: application/json\n\n" +
		`{"error":{"message":"no user","TEST_DYNAMIC_KEY_123":"x","alice":{"code":"x"}}}`
	dynamicList = "HTTP/1.1 200 OK\nContent-Type: application/json\n\n" +
		`{"items":[{"id":1}],"total":1,"acct_4411":{"page":1}}`
)

func TestUnusualNamesAreKeptWithANote(t *testing.T) {
	t.Parallel()

	notes := learnDynamic(t, false, `{"error":{"message":"Not Found","alice":{"code":"not_found"}}}`)
	if !strings.Contains(notes, "--strict") {
		t.Errorf("no note about unusual names: %q", notes)
	}
}

func TestStrictLeavesUnusualNamesOut(t *testing.T) {
	t.Parallel()

	notes := learnDynamic(t, true, `{"error":{"message":"Not Found"}}`)
	if strings.Contains(notes, "--strict") {
		t.Errorf("strict mode suggests itself: %q", notes)
	}
}

// learnDynamic checks the error body and returns the notes, which never show a name.
func learnDynamic(t *testing.T, strict bool, body string) string {
	t.Helper()

	profile, lines, err := learn.Profile(samples(t, dynamicList, dynamicError), strict)
	if err != nil {
		t.Fatal(err)
	}

	if got := profile.Errors[404].Body; got != body {
		t.Errorf("%s, want %s", got, body)
	}

	if want := (utgard.ListShape{Data: "items", Total: "total"}); profile.List != want {
		t.Errorf("list %+v, want %+v", profile.List, want)
	}

	notes := strings.Join(lines, "\n")
	if !strings.Contains(notes, "were left out") || regexp.MustCompile("123|alice|4411").MatchString(notes) {
		t.Errorf("notes %q", notes)
	}

	return notes
}

func FuzzProfile(f *testing.F) {
	f.Add(listSample, false)
	f.Add(missingSample, false)
	f.Add(lockedSample, false)
	f.Add(wrappedList, false)
	f.Add(wrappedRecord, true)
	f.Add(okHead+`{"code":1,"code":2,"item":{"id":1},"total":5}`, false)
	f.Add("HTTP/1.1 200 OK\nContent-Type: application/json\n\n{\"a.b\":[{}],\"total\":1}", true)
	f.Fuzz(func(t *testing.T, text string, strict bool) {
		sample, err := learn.Parse([]byte(text))
		if err != nil {
			return
		}

		profile, _, err := learn.Profile([]learn.Sample{sample}, strict)
		if err != nil {
			return
		}

		_, err = utgard.New(utgard.Config{
			Secret:  make([]byte, 32),
			Decoys:  []utgard.Decoy{{Path: "/users", Kind: "users", ID: 1}},
			Profile: profile,
		})
		if err != nil {
			t.Fatalf("learned an invalid profile %+v: %v", profile, err)
		}
	})
}

func samples(t *testing.T, texts ...string) []learn.Sample {
	t.Helper()

	parsed := make([]learn.Sample, len(texts))

	for i, text := range texts {
		var err error

		parsed[i], err = learn.Parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
	}

	return parsed
}
