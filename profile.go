package utgard

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
)

var (
	errProfileStatus = errors.New("profile errors support only 401, 403, 404, 405 and 429")
	errProfileBody   = errors.New("profile error body is not valid JSON")
)

// HostProfile makes decoys look like the application they sit in front of. The zero value is plain JSON.
type HostProfile struct {
	// Headers are set on every decoy response.
	Headers map[string]string
	// KeyPrefix starts every decoy key, as in "acme_live_". Empty derives one from the secret, such as
	// "krv_live_". Do not use a real vendor's prefix: secret scanners would report the key to that vendor.
	KeyPrefix string
	// KeyQuery names query parameters that may carry a key, besides the usual headers.
	KeyQuery []string
	// Errors holds the JSON body for statuses 401, 403, 404, 405 and 429.
	Errors map[int]string
}

func defaultErrors() map[int]string {
	return map[int]string{
		http.StatusUnauthorized:     `{"error":"unauthorized"}`,
		http.StatusForbidden:        `{"error":"forbidden"}`,
		http.StatusNotFound:         `{"error":"not found"}`,
		http.StatusMethodNotAllowed: `{"error":"method not allowed"}`,
		http.StatusTooManyRequests:  `{"error":"too many requests"}`,
	}
}

func (p HostProfile) isZero() bool {
	return reflect.ValueOf(p).IsZero()
}

// errorBodies returns the profile's bodies with defaults for the rest.
func (p HostProfile) errorBodies() (map[int]string, error) {
	bodies := defaultErrors()

	for status, body := range p.Errors {
		_, supported := bodies[status]
		if !supported {
			return nil, fmt.Errorf("status %d: %w", status, errProfileStatus)
		}

		if !json.Valid([]byte(body)) {
			return nil, fmt.Errorf("status %d: %w", status, errProfileBody)
		}

		bodies[status] = body
	}

	return bodies, nil
}
