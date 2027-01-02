package learn

import (
	"bytes"
	"cmp"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/bpradana/utgard"
)

var (
	namePattern     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,39}$`)
	camelPattern    = regexp.MustCompile(`[a-z][A-Z]`)
	uuidPattern     = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	prefixedPattern = regexp.MustCompile(`^[a-z]{1,16}_[0-9A-Za-z]+$`)
)

type object = map[string]any

// learnBody reads the envelope, the casing and the ID style from a list or a single record.
func (l *learner) learnBody(body []byte) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()

	var value any

	err := decoder.Decode(&value)
	if err != nil {
		l.notef("A 200 sample has no valid JSON body. Only its headers were used.")

		return
	}

	switch typed := value.(type) {
	case []any:
		l.profile.List = utgard.ListShape{Bare: true}
		l.learnItem(typed)
	case object:
		l.learnObject(typed, body)
	}
}

// learnObject tells a list, a wrapped record and a plain record apart.
func (l *learner) learnObject(body object, original []byte) {
	data := listName(body, l.names)
	items, _ := body[data].([]any) //nolint:errcheck // Without a list there are no items.

	// An empty array can be a detail of a wrapped record, such as "errors".
	if len(items) == 0 {
		record := recordName(body, l.names)
		if record != "" {
			l.record = cmp.Or(l.record, record)
			l.envelopes = append(l.envelopes, original)
			l.learnItem([]any{body[record]})

			return
		}
	}

	if data == "" {
		_, hasID := body["id"]
		l.bareRecord = l.bareRecord || hasID
		l.learnItem([]any{body})

		return
	}

	l.envelopes = append(l.envelopes, original)
	l.learnList(body, data)
	l.learnItem(items)
}

func (l *learner) learnList(body object, data string) {
	numbers := numberNames(body, l.names)
	shape := utgard.ListShape{
		Data:  data,
		Page:  pick(numbers, "page", "currentpage", "pagenumber"),
		Size:  pick(numbers, "pagesize", "perpage", "limit", "size"),
		Total: pick(numbers, "total", "totalcount", "totalitems", "totalelements", "count"),
		Pages: pick(numbers, "totalpages", "pagecount", "pages", "lastpage"),
	}
	shape.PageQuery = shape.Page[strings.LastIndexByte(shape.Page, '.')+1:]
	shape.SizeQuery = shape.Size[strings.LastIndexByte(shape.Size, '.')+1:]
	l.profile.List = shape

	if shape.Page != "" || shape.Size != "" {
		l.notef("The page query parameters are guesses from the response names. Check them.")
	}
}

// listName returns the name of the record array, preferring common names. Empty means the body is not a list.
func listName(body object, filter *nameFilter) string {
	_, record := body["id"]
	if record {
		return ""
	}

	names := slices.Concat([]string{"data", "items", "results", "records"}, slices.Sorted(maps.Keys(body)))
	for _, name := range names {
		items, ok := body[name].([]any)
		if ok && holdsObjects(items) && filter.keep(name) {
			return name
		}
	}

	return ""
}

func holdsObjects(items []any) bool {
	if len(items) == 0 {
		return true
	}

	_, ok := items[0].(object)

	return ok
}

// numberNames returns the names of numbers in the body and one level below it, outer names first.
func numberNames(body object, filter *nameFilter) []string {
	names := numbersIn(body, "")

	for _, group := range slices.Sorted(maps.Keys(body)) {
		inner, ok := body[group].(object)
		if ok && filter.keep(group) {
			names = append(names, numbersIn(inner, group+".")...)
		}
	}

	return names
}

func numbersIn(body object, prefix string) []string {
	var names []string

	for _, name := range slices.Sorted(maps.Keys(body)) {
		_, number := body[name].(json.Number)
		if number && namePattern.MatchString(name) {
			names = append(names, prefix+name)
		}
	}

	return names
}

func pick(names []string, wanted ...string) string {
	for _, want := range wanted {
		for _, name := range names {
			last := name[strings.LastIndexByte(name, '.')+1:]
			if strings.ToLower(strings.ReplaceAll(last, "_", "")) == want {
				return name
			}
		}
	}

	return ""
}

func (l *learner) learnItem(items []any) {
	if len(items) == 0 {
		return
	}

	item, ok := items[0].(object)
	if !ok {
		return
	}

	names := strings.Join(slices.Collect(maps.Keys(item)), " ")

	switch {
	case strings.Contains(names, "_"):
		l.profile.Casing = utgard.SnakeCase
	case camelPattern.MatchString(names):
		l.profile.Casing = utgard.CamelCase
	}

	style := idStyle(item["id"])
	if style == "" {
		l.notef("The ID format was not recognized. The profile uses UUIDs.")

		return
	}

	l.profile.IDs.Style = style
}

func idStyle(id any) utgard.IDStyle {
	switch typed := id.(type) {
	case json.Number:
		return utgard.IntegerIDs
	case string:
		if uuidPattern.MatchString(typed) {
			return utgard.UUIDs
		}

		if prefixedPattern.MatchString(typed) {
			return utgard.PrefixedIDs
		}
	}

	return ""
}
