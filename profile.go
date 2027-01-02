package utgard

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"reflect"
	"strings"

	"github.com/bpradana/utgard/internal/recordid"
)

const jsonType = "application/json"

var (
	errProfileStatus = errors.New("profile errors support only 401, 403, 404, 405 and 429")
	errProfileBody   = errors.New("error body does not match its JSON content type")
	errMediaType     = errors.New("media type is not JSON")
	errCasing        = errors.New("unknown casing")
)

// HostProfile makes decoys look like the application they sit in front of. The zero value is plain JSON. The command
// "utgard learn" writes a profile as JSON from sample responses.
type HostProfile struct {
	// Headers are set on every decoy response.
	Headers map[string]string `json:"headers,omitempty"`
	// KeyPrefix starts every decoy key, as in "acme_live_". Empty derives one from the secret, such as
	// "krv_live_". Do not use a real vendor's prefix: secret scanners would report the key to that vendor.
	KeyPrefix string `json:"keyPrefix,omitempty"`
	// KeyQuery names query parameters that may carry a key, besides the usual headers.
	KeyQuery []string `json:"keyQuery,omitempty"`
	// Errors holds the responses for statuses 401, 403, 404, 405 and 429.
	Errors map[int]ErrorResponse `json:"errors,omitempty"`
	// List names the data and paging fields of a list.
	List ListShape `json:"list,omitzero"`
	// Envelope adds constant fields to successful responses and wraps single records.
	Envelope Envelope `json:"envelope,omitzero"`
	// Casing applies to the field names of records and to the default list names.
	Casing Casing `json:"casing,omitempty"`
	// IDs selects how record IDs look.
	IDs IDFormat `json:"ids,omitzero"`
	// MediaTypes lists the JSON media types to serve. The first is the default. Nil serves application/json.
	MediaTypes []string `json:"mediaTypes,omitempty"`
}

// ErrorResponse is the fixed response for one status. Without a Content-Type header it has the default media type.
type ErrorResponse struct {
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body"`
}

func (r ErrorResponse) isJSON() bool {
	for name, value := range r.Headers {
		if http.CanonicalHeaderKey(name) == "Content-Type" {
			return isJSON(value)
		}
	}

	return true
}

// Casing is a naming style for JSON fields. The empty value is SnakeCase.
type Casing string

const (
	// SnakeCase writes created_at.
	SnakeCase Casing = "snake"
	// CamelCase writes createdAt.
	CamelCase Casing = "camel"
)

// IDFormat selects the style of record IDs. Changing it changes every ID.
type IDFormat struct {
	Style IDStyle `json:"style,omitempty"`
	// Prefixes sets the prefix by record kind for PrefixedIDs. Other kinds get a prefix from their name.
	Prefixes map[string]string `json:"prefixes,omitempty"`
}

// IDStyle names an ID format. The empty value is UUIDs.
type IDStyle string

const (
	// UUIDs writes encrypted version 4 UUIDs.
	UUIDs IDStyle = "uuid"
	// IntegerIDs writes JSON numbers that count up from a start chosen by the secret.
	IntegerIDs IDStyle = "integer"
	// PrefixedIDs writes encrypted IDs such as usr_7cDR2LsExsNnt9iONr7g4q.
	PrefixedIDs IDStyle = "prefixed"
)

func defaultErrors() map[int]ErrorResponse {
	return map[int]ErrorResponse{
		http.StatusUnauthorized:     {Body: `{"error":"unauthorized"}`},
		http.StatusForbidden:        {Body: `{"error":"forbidden"}`},
		http.StatusNotFound:         {Body: `{"error":"not found"}`},
		http.StatusMethodNotAllowed: {Body: `{"error":"method not allowed"}`},
		http.StatusTooManyRequests:  {Body: `{"error":"too many requests"}`},
	}
}

func (p HostProfile) isZero() bool {
	return reflect.ValueOf(p).IsZero()
}

func (p HostProfile) validate() error {
	if p.Casing != "" && p.Casing != SnakeCase && p.Casing != CamelCase {
		return fmt.Errorf("%q: %w", p.Casing, errCasing)
	}

	for _, mediaType := range p.MediaTypes {
		if !isJSON(mediaType) {
			return fmt.Errorf("%q: %w", mediaType, errMediaType)
		}
	}

	return p.List.validate()
}

// errorResponses returns the profile's responses with defaults for the rest.
func (p HostProfile) errorResponses() (map[int]ErrorResponse, error) {
	responses := defaultErrors()

	for status, custom := range p.Errors {
		_, supported := responses[status]
		if !supported {
			return nil, fmt.Errorf("status %d: %w", status, errProfileStatus)
		}

		if custom.isJSON() && !json.Valid([]byte(custom.Body)) {
			return nil, fmt.Errorf("status %d: %w", status, errProfileBody)
		}

		responses[status] = custom
	}

	return responses, nil
}

func (p HostProfile) recordIDs() recordid.Format {
	return recordid.Format{Style: recordid.Style(p.IDs.Style), Prefixes: p.IDs.Prefixes}
}

// mediaType returns the first served type that the Accept header names, or the default.
func (p HostProfile) mediaType(accept string) string {
	if len(p.MediaTypes) == 0 {
		return jsonType
	}

	for _, served := range p.MediaTypes {
		name, _, _ := strings.Cut(served, ";")
		if strings.Contains(accept, name) {
			return served
		}
	}

	return p.MediaTypes[0]
}

func (p HostProfile) fieldName(name string) string {
	if p.Casing != CamelCase {
		return name
	}

	words := strings.Split(name, "_")
	for i, word := range words[1:] {
		if word != "" {
			words[i+1] = strings.ToUpper(word[:1]) + word[1:]
		}
	}

	return strings.Join(words, "")
}

func isJSON(contentType string) bool {
	name, _, err := mime.ParseMediaType(contentType)

	return err == nil && (name == jsonType || strings.HasSuffix(name, "+json"))
}
