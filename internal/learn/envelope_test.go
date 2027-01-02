package learn_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/learn"
)

const (
	dataName = "data"
	okHead   = "HTTP/1.1 200 OK\nContent-Type: application/json\n\n"

	wrappedList = okHead + `{"code":200,"message":"SECRET users found","success":true,"entity":"SECRETusers",` +
		`"took":81345,"request_id":"SECRETid","timestamp":"SECRETtime","data":[{"id":4821,"name":"SECRETname"}],` +
		`"meta":{"page":1,"per_page":20,"total":9377,"total_pages":469}}`
	wrappedRecord = okHead + `{"code":200,"message":"SECRET user found","success":true,"entity":"SECRETusers","took":5,` +
		`"request_id":"SECRETid","timestamp":"SECRETtime","data":{"id":4821,"name":"SECRETname"}}`

	genericFields = `{"code":200,"message":"OK","success":true,"entity":"ok","took":0}`
)

func TestEnvelope(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		samples []string
		fields  string
		record  string
		note    string
	}{
		"list and record": {[]string{wrappedList, wrappedRecord}, genericFields, dataName, "are generic"},
		"only a list":     {[]string{wrappedList}, genericFields, dataName, "single record is a guess"},
		"only a record":   {[]string{wrappedRecord}, genericFields, dataName, "change per request"},
		"empty array": {
			[]string{okHead + `{"item":{"id":1},"errors":[]}`, okHead + `{"data":[{"id":1}],"total":1}`},
			`{"errors":[]}`, "item", "",
		},
		"only a wrapper":      {[]string{okHead + `{"result":{"id":1}}`}, "", "result", ""},
		"record without it":   {[]string{wrappedList, okHead + `{"id":1}`}, "", "", "do not match"},
		"list without it":     {[]string{okHead + `[{"id":1}]`, wrappedRecord}, "", dataName, "do not match"},
		"list with an object": {[]string{okHead + `{"user":{"id":1},"items":[{"id":2}]}`}, `{"user":{"id":0}}`, "items", ""},
		"name of the other": {
			[]string{okHead + `{"data":[{"id":1}],"item":null}`, okHead + `{"item":{"id":1}}`}, "", "item", "",
		},
	} {
		profile, notes, err := learn.Profile(samples(t, tc.samples...), false)
		if err != nil {
			t.Fatal(err)
		}

		got, noted := profile.Envelope, strings.Contains(strings.Join(notes, "\n"), tc.note)
		if string(got.Fields) != tc.fields || got.Record != tc.record || !noted {
			t.Errorf("%s: fields %s, record %q, notes %q", name, got.Fields, got.Record, notes)
		}

		assertUsable(t, profile, notes)
	}
}

func TestPageCount(t *testing.T) {
	t.Parallel()

	profile, _, err := learn.Profile(samples(t, wrappedList), false)
	if err != nil || profile.List.Pages != "meta.total_pages" {
		t.Errorf("page count %q, %v", profile.List.Pages, err)
	}
}

func TestStrictEnvelope(t *testing.T) {
	t.Parallel()

	profile, _, err := learn.Profile(samples(t, okHead+`{"code":200,"alice":"x y","data":{"id":1}}`), true)
	if err != nil || string(profile.Envelope.Fields) != `{"code":200}` {
		t.Errorf("fields %s, %v", profile.Envelope.Fields, err)
	}
}

// assertUsable checks that an engine accepts the profile and that it holds no value of a sample.
func assertUsable(t *testing.T, profile utgard.HostProfile, notes []string) {
	t.Helper()

	_, err := utgard.New(utgard.Config{
		Secret:  make([]byte, 32),
		Decoys:  []utgard.Decoy{{Path: "/users", Kind: "users", ID: 1}},
		Profile: profile,
	})
	if err != nil {
		t.Errorf("profile %+v: %v", profile, err)
	}

	saved, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}

	output := string(saved) + strings.Join(notes, "\n")
	for _, value := range []string{"SECRET", "4821", "81345", "9377", "469"} {
		if strings.Contains(output, value) {
			t.Errorf("%q from a sample is in the output: %s", value, output)
		}
	}
}
