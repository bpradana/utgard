package learn

import (
	"mime"
	"net/http"
	"slices"
	"strings"
)

// safeValues returns the values that may be saved for a header. Each is a public keyword, never captured data.
func safeValues(name string) []string {
	return map[string][]string{
		"X-Content-Type-Options": {"nosniff"},
		"X-Frame-Options":        {"DENY", "SAMEORIGIN"},
		"Cache-Control":          {"no-store", "no-cache", "private", "must-revalidate", "max-age=0"},
		"Pragma":                 {"no-cache"},
		"Referrer-Policy":        {"no-referrer", "same-origin", "strict-origin", "strict-origin-when-cross-origin"},
		"X-Xss-Protection":       {"0"},
		"Www-Authenticate":       {"Basic", "Bearer"},
	}[name]
}

// safeHeaders keeps known headers with known values and notes the others by name.
func (l *learner) safeHeaders(header http.Header) map[string]string {
	kept := map[string]string{}

	for name, values := range header {
		switch name {
		case "Content-Type", "Content-Length", "Transfer-Encoding", "Connection", "Date", "Allow":
			continue
		}

		value, ok := safeValue(name, strings.Join(values, ", "))
		if !ok {
			l.notef("Header %s has a value that is not saved. Add it to the profile by hand if it is constant.", name)

			continue
		}

		if name == "Www-Authenticate" {
			name = "WWW-Authenticate"
		}

		kept[name] = value
	}

	if len(kept) == 0 {
		return nil
	}

	return kept
}

func safeValue(name, value string) (string, bool) {
	allowed := safeValues(name)

	if name == "Www-Authenticate" {
		// The parameters can hold a realm or a nonce. Keep the scheme.
		value, _, _ = strings.Cut(value, " ")
	}

	for part := range strings.SplitSeq(value, ",") {
		if !slices.Contains(allowed, strings.TrimSpace(part)) {
			return "", false
		}
	}

	return value, true
}

// mediaType returns the content type with only its charset, and whether it is JSON.
func mediaType(header http.Header) (string, bool) {
	name, parameters, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err != nil {
		return "", false
	}

	kept := map[string]string{}
	if strings.EqualFold(parameters["charset"], "utf-8") {
		kept["charset"] = parameters["charset"]
	}

	isJSON := name == "application/json" || strings.HasSuffix(name, "+json")

	return mime.FormatMediaType(name, kept), isJSON
}
