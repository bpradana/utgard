package learn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// learnEnvelope reads the constant fields around lists and wrapped records. It runs after all samples, because a name
// that holds the data of one sample cannot be a constant field of another.
func (l *learner) learnEnvelope() {
	l.profile.Envelope.Record = l.record
	if l.bareRecord {
		l.profile.Envelope.Record = ""
	}

	fields := l.constantFields()
	if fields == "" {
		return
	}

	if l.profile.List.Bare || l.bareRecord {
		l.notef("The samples do not match: only some have fields around the data. Those fields were left out.")

		return
	}

	if l.record == "" {
		l.profile.Envelope.Record = l.profile.List.Data
		l.notef("The name around a single record is a guess from the list. Add a sample of a record, or check it.")
	}

	l.profile.Envelope.Fields = json.RawMessage(fields)
	l.notef("The values of the envelope fields are generic. Compare them with the host and edit them.")
}

// constantFields returns the fields of the first sample that has any. Empty means that no sample has one.
func (l *learner) constantFields() string {
	first := ""

	for _, body := range l.envelopes {
		fields := l.fieldsOf(body)

		switch {
		case fields == "" || fields == first:
		case first == "":
			first = fields
		default:
			l.notef("The samples have different envelope fields. The profile has those of the first one.")
		}
	}

	return first
}

// fieldsOf returns the constant fields of one body in order, with generic values.
func (l *learner) fieldsOf(body []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()

	values := replacer{decoder: decoder, status: http.StatusOK, names: l.names}
	values.skip() // The opening brace.

	used := l.dataNames()

	var members []string

	for decoder.More() {
		token, _ := decoder.Token() //nolint:errcheck // The body is valid JSON.
		name := fmt.Sprint(token)

		if used[name] || l.varies(name) || !l.names.keep(name) {
			var skipped json.RawMessage

			_ = decoder.Decode(&skipped) //nolint:errcheck // The body is valid JSON.

			continue
		}

		used[name] = true
		members = append(members, strconv.Quote(name)+":"+succeed(name, values.next()))
	}

	if len(members) == 0 {
		return ""
	}

	return "{" + strings.Join(members, ",") + "}"
}

// dataNames returns the names that the data and the paging use. Without a list sample, those are the default names.
func (l *learner) dataNames() map[string]bool {
	list := l.profile.List
	names := []string{l.record, list.Data, list.Page, list.Size, list.Total, list.Pages}

	if list.Data == "" {
		names = append(names, "data", "page", "page_size", "pageSize", "total")
	}

	used := map[string]bool{}

	for _, name := range names {
		parent, _, _ := strings.Cut(name, ".")
		used[parent] = true
	}

	return used
}

// varies recognizes names whose value belongs to one request or one page. A constant would give the decoy away.
func (l *learner) varies(name string) bool {
	switch strings.ToLower(strings.ReplaceAll(name, "_", "")) {
	case "requestid", "traceid", "correlationid", "timestamp", "time", "servertime",
		"next", "prev", "previous", "links", "cursor", "nextcursor", "hasnext", "hasmore", "hasprevious":
		l.notef("Some fields around the data change per request or page, and were left out. A decoy cannot imitate them.")

		return true
	default:
		return false
	}
}

// succeed turns a generic false into true where a successful response says so.
func succeed(name, value string) string {
	if value == "false" && (strings.EqualFold(name, "success") || strings.EqualFold(name, "ok")) {
		return "true"
	}

	return value
}

// recordName returns the name of an object with an ID, preferring common names. Empty means there is no such object.
func recordName(body object, filter *nameFilter) string {
	_, record := body["id"]
	if record {
		return ""
	}

	names := slices.Concat([]string{"data", "item", "result", "record"}, slices.Sorted(maps.Keys(body)))
	for _, name := range names {
		inner, ok := body[name].(object)
		if !ok {
			continue
		}

		_, record = inner["id"]
		if record && filter.keep(name) {
			return name
		}
	}

	return ""
}
