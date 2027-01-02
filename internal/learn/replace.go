package learn

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// replaceValues returns an error body with the same names and types but generic values. It keeps a final line break.
func replaceValues(body []byte, status int, isJSON bool) (string, bool) {
	text := http.StatusText(status)

	if json.Valid(body) {
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.UseNumber()

		text = replacer{decoder: decoder, status: status}.next()
	} else if isJSON {
		return "", false
	}

	if bytes.HasSuffix(body, []byte("\n")) {
		text += "\n"
	}

	return text, true
}

// replacer walks tokens of valid JSON, because decoding into a map would lose the order of names.
type replacer struct {
	decoder *json.Decoder
	status  int
}

func (r replacer) next() string {
	token, err := r.decoder.Token()
	if err != nil {
		return "null"
	}

	switch typed := token.(type) {
	case json.Delim:
		return r.container(typed)
	case string:
		return strconv.Quote(r.text(typed))
	case json.Number:
		return r.number(typed)
	case bool:
		return "false"
	default:
		return "null"
	}
}

func (r replacer) container(open json.Delim) string {
	if open == '{' {
		return r.object()
	}

	return r.array()
}

// number keeps a copy of the status and replaces any other number.
func (r replacer) number(original json.Number) string {
	status := strconv.Itoa(r.status)
	if original.String() == status {
		return status
	}

	return "0"
}

// skip drops a closing delimiter.
func (r replacer) skip() {
	_, err := r.decoder.Token()
	if err != nil {
		return // The body is valid JSON, so this cannot happen.
	}
}

// object drops names that are not plain identifiers, because such a name can be data.
func (r replacer) object() string {
	var members []string

	for r.decoder.More() {
		token, _ := r.decoder.Token() //nolint:errcheck // The body is valid JSON.
		value := r.next()

		name, ok := token.(string)
		if ok && namePattern.MatchString(name) {
			members = append(members, strconv.Quote(name)+":"+value)
		}
	}

	r.skip()

	return "{" + strings.Join(members, ",") + "}"
}

// array keeps the first element, which shows the type of the others.
func (r replacer) array() string {
	first := ""

	for position := 0; r.decoder.More(); position++ {
		value := r.next()
		if position == 0 {
			first = value
		}
	}

	r.skip()

	return "[" + first + "]"
}

// text turns a sentence into "Not Found" and a code into "not_found".
func (r replacer) text(original string) string {
	generic := http.StatusText(r.status)
	if strings.Contains(original, " ") {
		return generic
	}

	return strings.ToLower(strings.ReplaceAll(generic, " ", "_"))
}
