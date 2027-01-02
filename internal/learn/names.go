package learn

import "strings"

// nameFilter decides which JSON names may enter a profile. A name can be data, as in {"alice": {…}}. Nothing in a
// sample tells the two apart for certain, so unusual names are counted for a note and left out in strict mode.
type nameFilter struct {
	strict           bool
	dropped, unusual map[string]bool
}

func newNameFilter(strict bool) *nameFilter {
	return &nameFilter{strict: strict, dropped: map[string]bool{}, unusual: map[string]bool{}}
}

func (f *nameFilter) keep(name string) bool {
	switch {
	case !namePattern.MatchString(name) || strings.ContainsAny(name, "0123456789"):
		f.dropped[name] = true

		return false
	case isCommonName(name):
		return true
	case f.strict:
		f.dropped[name] = true

		return false
	default:
		f.unusual[name] = true

		return true
	}
}

// isCommonName knows the usual names of errors and lists in any casing.
func isCommonName(name string) bool {
	switch strings.ToLower(strings.ReplaceAll(name, "_", "")) {
	case "error", "errors", "message", "messages", "msg", "code", "errorcode", "errormessage", "errordescription",
		"status", "statuscode", "title", "detail", "details", "description", "reason", "type", "instance", "hint",
		"path", "method", "timestamp", "time", "requestid", "traceid", "trace", "correlationid", "args", "params",
		"field", "fields", "success", "ok", "result", "retry", "retryafter", "docs", "documentationurl", "helpurl",
		"data", "item", "items", "entity", "results", "records", "meta", "metadata", "pagination", "paging", "page", "total":
		return true
	default:
		return false
	}
}

// noteNames adds what the filter found in one sample.
func (l *learner) noteNames(status int, names *nameFilter) {
	if len(names.dropped) > 0 {
		l.notef("%d names in a %d sample can be data and were left out. Add them by hand if the host always sends them.",
			len(names.dropped), status)
	}

	if len(names.unusual) > 0 {
		l.notef("%d names in a %d sample are unusual. Check that none is data, or use --strict to leave them out.",
			len(names.unusual), status)
	}
}
