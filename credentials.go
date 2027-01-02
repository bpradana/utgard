package utgard

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bpradana/utgard/internal/decoykey"
	"github.com/bpradana/utgard/internal/subkey"
)

const (
	maxCredentialLength = 512
	maxQueryLength      = 8192
)

// findKey returns the first decoy key in the request. It allocates nothing when the request has no credentials.
func (e *Engine) findKey(r *http.Request) (decoykey.Key, bool) {
	for _, name := range [...]string{"Authorization", "X-Api-Key", "Api-Key"} {
		for _, value := range r.Header[name] {
			key, ok := e.parseCredential(value)
			if ok {
				return key, true
			}
		}
	}

	return e.findQueryKey(r.URL.RawQuery)
}

func (e *Engine) findQueryKey(raw string) (decoykey.Key, bool) {
	if raw == "" || len(e.profile.KeyQuery) == 0 || len(raw) > maxQueryLength {
		return decoykey.Key{}, false
	}

	// Malformed pairs are dropped. The valid ones are still worth checking.
	values, _ := url.ParseQuery(raw) //nolint:errcheck // See above.

	for _, name := range e.profile.KeyQuery {
		for _, value := range values[name] {
			key, ok := e.parseCredential(value)
			if ok {
				return key, true
			}
		}
	}

	return decoykey.Key{}, false
}

// parseCredential accepts a bare key, a key after any scheme, and a key as the Basic user name or password.
func (e *Engine) parseCredential(value string) (decoykey.Key, bool) {
	if len(value) > maxCredentialLength {
		return decoykey.Key{}, false
	}

	scheme, token, found := strings.Cut(strings.TrimSpace(value), " ")
	if !found {
		return e.parseKey(scheme)
	}

	if !strings.EqualFold(scheme, "Basic") {
		return e.parseKey(strings.TrimSpace(token))
	}

	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(token))
	if err != nil {
		return decoykey.Key{}, false
	}

	user, password, _ := strings.Cut(string(decoded), ":")

	key, ok := e.parseKey(user)
	if ok {
		return key, true
	}

	return e.parseKey(password)
}

// parseKey ignores the prefix, so a key survives a rotation, a profile change and a visitor who trims it. A key from a
// future window was never issued. Allow one window for replicas with different clocks.
func (e *Engine) parseKey(text string) (decoykey.Key, bool) {
	if len(text) < decoykey.Length {
		return decoykey.Key{}, false
	}

	key, ok := e.keys.Decode(text[len(text)-decoykey.Length:])
	if !ok || key.Window > decoykey.Window(time.Now())+1 {
		return decoykey.Key{}, false
	}

	return key, true
}

// defaultKeyPrefix returns three consonants chosen by the secret and a common suffix. Three consonants cannot form the
// two-letter prefixes that real vendors use.
func defaultKeyPrefix(secret []byte) (string, error) {
	const letters = "bcdfghjklmnpqrstvwxyz"

	seed, err := subkey.Derive(secret, "utgard/v1/key-prefix")
	if err != nil {
		return "", fmt.Errorf("decoy key prefix: %w", err)
	}

	var prefix strings.Builder
	for _, value := range seed[:3] {
		prefix.WriteByte(letters[int(value)%len(letters)])
	}

	return prefix.String() + "_live_", nil
}
