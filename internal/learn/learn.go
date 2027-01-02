// Package learn builds a host profile from sample responses. It keeps structure only: names, types, media types and
// a fixed set of harmless header values. It replaces every other value.
package learn

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/bpradana/utgard"
)

var errNoSamples = errors.New("at least one sample is required")

type learner struct {
	profile utgard.HostProfile
	notes   map[string]bool
	strict  bool

	// What the successful samples showed. learnEnvelope combines it.
	names      *nameFilter
	envelopes  [][]byte // Bodies with a list or a record below a name.
	record     string   // The name that holds a single record.
	bareRecord bool
}

// Profile combines samples. The notes name what was skipped or needs a manual check. They contain no captured text.
// In strict mode, a name that is not common in errors and lists is left out.
func Profile(samples []Sample, strict bool) (utgard.HostProfile, []string, error) {
	if len(samples) == 0 {
		return utgard.HostProfile{}, nil, errNoSamples
	}

	state := &learner{notes: map[string]bool{}, strict: strict, names: newNameFilter(strict)}

	// Successful samples set the common headers, so errors only need to add their own.
	for _, sample := range samples {
		if sample.status == http.StatusOK {
			state.learnSuccess(sample)
		}
	}

	state.learnEnvelope()
	state.noteNames(http.StatusOK, state.names)

	for _, sample := range samples {
		if sample.status != http.StatusOK {
			state.learnError(sample)
		}
	}

	return state.profile, slices.Sorted(maps.Keys(state.notes)), nil
}

func (l *learner) notef(format string, args ...any) {
	l.notes[fmt.Sprintf(format, args...)] = true
}

func (l *learner) learnSuccess(sample Sample) {
	if l.profile.Headers == nil {
		l.profile.Headers = l.safeHeaders(sample.header)
	}

	contentType, isJSON := mediaType(sample.header)
	if !isJSON {
		l.notef("A 200 sample is not JSON and was skipped.")

		return
	}

	if !slices.Contains(l.profile.MediaTypes, contentType) {
		l.profile.MediaTypes = append(l.profile.MediaTypes, contentType)
	}

	l.learnBody(sample.body)
}

func (l *learner) learnError(sample Sample) {
	switch sample.status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed,
		http.StatusTooManyRequests:
	default:
		l.notef("A sample with status %d was skipped. A profile holds 200, 401, 403, 404, 405 and 429.", sample.status)

		return
	}

	contentType, isJSON := mediaType(sample.header)
	if contentType == "" {
		contentType = "text/plain"
	}

	names := newNameFilter(l.strict)

	body, ok := replaceValues(sample.body, sample.status, isJSON, names)
	if !ok {
		l.notef("The %d sample has a JSON content type but no valid JSON body. It was skipped.", sample.status)

		return
	}

	l.noteNames(sample.status, names)

	headers := l.safeHeaders(sample.header)
	if headers == nil {
		headers = map[string]string{}
	}

	maps.DeleteFunc(headers, func(name, value string) bool { return l.profile.Headers[name] == value })

	headers["Content-Type"] = contentType

	if l.profile.Errors == nil {
		l.profile.Errors = map[int]utgard.ErrorResponse{}
	}

	l.profile.Errors[sample.status] = utgard.ErrorResponse{Headers: headers, Body: body}
	l.notef("The text of the %d response is generic. Compare it with the host and edit it.", sample.status)
}
