package utgard_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/bpradana/utgard"
)

const thingsPath = "/api/things"

func envelopeConfig(records int) utgard.Config {
	source := &tableSource{}
	for range records {
		source.records = append(source.records, utgard.Record{Fields: []utgard.Field{{Name: "n", Value: 1}}})
	}

	cfg := tableConfig(source)
	cfg.Profile.Envelope = utgard.Envelope{
		Fields: json.RawMessage(`{"code": 200, "a": {"z": 1, "b": []}}`), Record: "data",
	}
	cfg.Profile.List = utgard.ListShape{
		Data: "data", Page: "meta.page", Size: "meta.per_page", Total: "meta.total", Pages: "meta.total_pages",
		SizeQuery: "per_page",
	}

	return cfg
}

// plainBody replaces generated values with names.
func plainBody(body string) string {
	body = regexp.MustCompile(`"id":"[^"]+"`).ReplaceAllString(body, `"id":ID`)

	return regexp.MustCompile(`"api_key":"[^"]+"`).ReplaceAllString(body, `"api_key":KEY`)
}

func TestEnvelope(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		change       func(*utgard.Config)
		list, record string
	}{
		"profile": {
			func(*utgard.Config) {},
			`{"code":200,"a":{"z":1,"b":[]},"data":[{"id":ID,"n":1}],` +
				`"meta":{"page":1,"per_page":1,"total":3,"total_pages":3}}`,
			`{"code":200,"a":{"z":1,"b":[]},"data":{"id":ID,"n":1}}`,
		},
		"decoy replaces the fields": {
			func(cfg *utgard.Config) {
				cfg.Decoys[0].EnvelopeFields = json.RawMessage(`{"message":"things retrieved"}`)
				cfg.Decoys[0].Issues = true
			},
			`{"message":"things retrieved","data":[{"id":ID,"n":1}],` +
				`"meta":{"page":1,"per_page":1,"total":3,"total_pages":3}}`,
			`{"message":"things retrieved","data":{"id":ID,"n":1,"api_key":KEY}}`,
		},
		"decoy without fields": {
			func(cfg *utgard.Config) { cfg.Decoys[0].EnvelopeFields = json.RawMessage(`{}`) },
			`{"data":[{"id":ID,"n":1}],"meta":{"page":1,"per_page":1,"total":3,"total_pages":3}}`,
			`{"data":{"id":ID,"n":1}}`,
		},
		"only a wrapped record": {
			func(cfg *utgard.Config) {
				cfg.Profile.List = utgard.ListShape{Bare: true, SizeQuery: "per_page"}
				cfg.Profile.Envelope = utgard.Envelope{Fields: nil, Record: `it"em`}
			},
			`[{"id":ID,"n":1}]`, `{"it\"em":{"id":ID,"n":1}}`,
		},
	} {
		cfg := envelopeConfig(3)
		tc.change(&cfg)
		handler := newEngine(t, cfg).Middleware(unreachable(t))
		list := do(handler, http.MethodGet, thingsPath+"?per_page=1", nil).Body.String()
		id := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(list)[1]
		record := do(handler, http.MethodGet, thingsPath+"/"+id, nil).Body.String()

		if plainBody(list) != tc.list || plainBody(record) != tc.record {
			t.Errorf("%s:\nlist   %s\nwant   %s\nrecord %s\nwant   %s", name, list, tc.list, record, tc.record)
		}
	}
}

func TestPageCount(t *testing.T) {
	t.Parallel()

	for records, want := range map[int]string{
		0: `"data":[],"meta":{"page":1,"per_page":2,"total":0,"total_pages":0}}`,
		4: `"total":4,"total_pages":2}}`,
		5: `"total":5,"total_pages":3}}`,
	} {
		handler := newEngine(t, envelopeConfig(records)).Middleware(unreachable(t))

		body := do(handler, http.MethodGet, thingsPath+"?per_page=2", nil).Body.String()
		if !strings.HasSuffix(body, want) {
			t.Errorf("%d records: %s, want %s", records, body, want)
		}
	}
}

// Errors have their own bodies in the profile, and HEAD must promise the length that GET sends.
func TestEnvelopeKeepsErrorsAndHead(t *testing.T) {
	t.Parallel()

	handler := newEngine(t, envelopeConfig(1)).Middleware(unreachable(t))
	missing := do(handler, http.MethodGet, thingsPath+"/00000000-0000-4000-8000-000000000000", nil)

	if missing.Code != http.StatusNotFound || missing.Body.String() != `{"error":"not found"}` {
		t.Errorf("404: %d %s", missing.Code, missing.Body)
	}

	body := do(handler, http.MethodGet, thingsPath, nil).Body.String()
	id := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(body)[1]

	for _, path := range []string{thingsPath, thingsPath + "/" + id} {
		length := strconv.Itoa(do(handler, http.MethodGet, path, nil).Body.Len())

		head := do(handler, http.MethodHead, path, nil)
		if head.Header().Get("Content-Length") != length || head.Body.Len() != 0 {
			t.Errorf("HEAD %s: length %s, want %s", path, head.Header().Get("Content-Length"), length)
		}
	}
}

func TestEnvelopeRejects(t *testing.T) {
	t.Parallel()

	fields := func(text string) func(*utgard.Config) {
		return func(cfg *utgard.Config) { cfg.Profile.Envelope.Fields = json.RawMessage(text) }
	}

	for name, change := range map[string]func(*utgard.Config){
		"not JSON":      fields(`{"code":`),
		"two values":    fields(`{} {}`),
		"array":         fields(`[1]`),
		"null":          fields(`null`),
		"repeated name": fields(`{"code":1,"c\u006fde":2}`),
		"data name":     fields(`{"data":1}`),
		"paging parent": fields(`{"meta":1}`),
		"default name": func(cfg *utgard.Config) {
			cfg.Profile.List = utgard.ListShape{}
			cfg.Profile.Casing = utgard.CamelCase
			cfg.Profile.Envelope.Fields = json.RawMessage(`{"pageSize":1}`)
		},
		"record name": func(cfg *utgard.Config) { cfg.Profile.Envelope.Record = "code" },
		"no record":   func(cfg *utgard.Config) { cfg.Profile.Envelope.Record = "" },
		"deep record": func(cfg *utgard.Config) { cfg.Profile.Envelope.Record = "data.item" },
		"bare list":   func(cfg *utgard.Config) { cfg.Profile.List = utgard.ListShape{Bare: true} },
		"pages only":  func(cfg *utgard.Config) { cfg.Profile.List = utgard.ListShape{Pages: "pages"} },
	} {
		cfg := envelopeConfig(1)
		change(&cfg)

		_, err := utgard.New(cfg)
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestEnvelopeErrorNamesTheDecoy(t *testing.T) {
	t.Parallel()

	cfg := envelopeConfig(1)
	cfg.Decoys[0].EnvelopeFields = json.RawMessage(`{"data":"private text"}`)

	_, err := utgard.New(cfg)
	if err == nil || !strings.Contains(err.Error(), thingsPath) || strings.Contains(err.Error(), "private text") {
		t.Errorf("got %v", err)
	}
}

func FuzzEnvelope(f *testing.F) {
	f.Add(`{"code":200,"message":"OK"}`, "data")
	f.Add(`{"a":{"a":[1,"\u2028"]}}`, "\x01\xff")
	f.Add(`{}`, "")
	f.Fuzz(func(t *testing.T, fields, record string) {
		cfg := envelopeConfig(1)
		cfg.Profile.Envelope = utgard.Envelope{Fields: json.RawMessage(fields), Record: record}

		engine, err := utgard.New(cfg)
		if err != nil {
			return
		}

		handler := engine.Middleware(http.NotFoundHandler())
		list := do(handler, http.MethodGet, thingsPath, nil).Body.Bytes()
		id := regexp.MustCompile(`"id":"([0-9a-f-]{36})"`).FindSubmatch(list)[1]
		single := do(handler, http.MethodGet, thingsPath+"/"+string(id), nil).Body.Bytes()

		if !json.Valid(list) || !json.Valid(single) {
			t.Errorf("invalid JSON:\n%s\n%s", list, single)
		}
	})
}
