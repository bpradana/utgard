package utgard

import (
	"net/http/httptest"
	"testing"
)

func TestMergeVary(t *testing.T) {
	e := engine(t)

	for value, want := range map[string]string{
		"Accept-Encoding": "Origin, Accept-Encoding, Accept",
		"accept, ORIGIN":  "Origin, accept",
		"*":               "*",
	} {
		w := httptest.NewRecorder()
		w.Header().Add("Vary", "Origin")
		w.Header().Add("Vary", value)
		e.ServeHTTP(w, httptest.NewRequest("GET", "/api/admin", nil))

		if got := w.Header().Get("Vary"); got != want {
			t.Errorf("Vary = %q, want %q", got, want)
		}
	}
}

func TestStatusOnlyHookSuppressesToken(t *testing.T) {
	for _, status := range []int{202, 403} {
		calls := 0
		e := engine(t, WithHoneytokens("configuration"), WithResponseHook(func(_ Request, r *Response) {
			calls++
			r.Status = status
		}))

		out, _ := e.HandleWithMetadata(t.Context(), Request{"GET", "/api/config", ""}, Metadata{ClientID: "visitor"})
		if calls != 1 || out.Status != status || len(out.Body) != 0 || len(e.origins.(*memoryState).items) != 0 {
			t.Fatalf("status %d, response %d, bytes %d, calls %d", status, out.Status, len(out.Body), calls)
		}
	}
}
