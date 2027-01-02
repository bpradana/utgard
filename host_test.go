package utgard_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/learn"
)

const membersPath = "/host/members"

// hostFixture is a small application with its own envelope, casing, integer IDs and errors.
func hostFixture() http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, status int, body string) {
		w.Header().Set("Content-Type", jsonUTF8)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(status)

		_, err := io.WriteString(w, body)
		if err != nil {
			panic(err)
		}
	}
	failure := func(w http.ResponseWriter, status int, code string) {
		reply(w, status, fmt.Sprintf(`{"error":{"code":%q,"message":%q}}`, code, http.StatusText(status)))
	}

	mux.HandleFunc(membersPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			failure(w, http.StatusMethodNotAllowed, "method_not_allowed")

			return
		}

		if r.Method == http.MethodHead {
			reply(w, http.StatusOK, "") // A server drops the body of a HEAD response.

			return
		}

		reply(w, http.StatusOK, `{"items":[{"id":31,"name":"Ann","email":"ann@host.test","admin":false,"active":true,`+
			`"createdAt":"2026-01-02T03:04:05Z"}],"meta":{"page":1,"perPage":20,"total":1}}`)
	})
	mux.HandleFunc("/host/private", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		failure(w, http.StatusUnauthorized, "unauthorized")
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		failure(w, http.StatusNotFound, "not_found")
	})

	return mux
}

func TestDecoysMatchTheHost(t *testing.T) {
	t.Parallel()

	host := hostFixture()
	cfg := config()
	cfg.Profile = learnFrom(t, host, [][2]string{
		{http.MethodGet, membersPath},
		{http.MethodGet, "/host/private"},
		{http.MethodGet, "/host/missing"},
		{http.MethodPost, membersPath},
	})
	decoys := newEngine(t, cfg).Middleware(unreachable(t))

	for _, tc := range []struct{ method, host, decoy string }{
		{http.MethodGet, membersPath, usersPath},
		{http.MethodHead, membersPath, usersPath},
		{http.MethodPost, membersPath, usersPath},
		{http.MethodGet, "/host/private", servicesPath},
		{http.MethodGet, "/host/missing", usersPath + "/1"},
	} {
		want, got := do(host, tc.method, tc.host, nil), do(decoys, tc.method, tc.decoy, nil)
		if got.Code != want.Code {
			t.Errorf("%s %s: status %d, the host has %d", tc.method, tc.decoy, got.Code, want.Code)
		}

		assertSameHeaders(t, tc.decoy, got.Header(), want.Header())

		if !reflect.DeepEqual(shape(t, got), shape(t, want)) {
			t.Errorf("%s %s:\ndecoy %s\nhost  %s", tc.method, tc.decoy, got.Body, want.Body)
		}
	}
}

func assertSameHeaders(t *testing.T, name string, got, want http.Header) {
	t.Helper()

	got, want = got.Clone(), want.Clone()
	got.Del("Content-Length")
	want.Del("Content-Length")

	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: headers %v, the host has %v", name, got, want)
	}
}

func learnFrom(t *testing.T, host http.Handler, requests [][2]string) utgard.HostProfile {
	t.Helper()

	samples := make([]learn.Sample, 0, len(requests))

	for _, request := range requests {
		response := do(host, request[0], request[1], nil)

		var saved bytes.Buffer

		err := response.Result().Write(&saved)
		if err != nil {
			t.Fatal(err)
		}

		sample, err := learn.Parse(saved.Bytes())
		if err != nil {
			t.Fatal(err)
		}

		samples = append(samples, sample)
	}

	profile, _, err := learn.Profile(samples, false)
	if err != nil {
		t.Fatal(err)
	}

	return profile
}

// shape replaces every value with its type and keeps the first element of each array.
func shape(t *testing.T, response *httptest.ResponseRecorder) any {
	t.Helper()

	if response.Body.Len() == 0 {
		return nil
	}

	var value any

	err := json.Unmarshal(response.Body.Bytes(), &value)
	if err != nil {
		t.Fatal(err)
	}

	return typesOf(value)
}

func typesOf(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		shapes := map[string]any{}
		for name, child := range typed {
			shapes[name] = typesOf(child)
		}

		return shapes
	case []any:
		return []any{typesOf(typed[0])}
	default:
		return fmt.Sprintf("%T", value)
	}
}
