package utgard_test

import (
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/bpradana/utgard"
)

// A shared cache must not hand the key of one visitor to another, and above all not a refusal to everyone.
func TestCachesDoNotStoreKeysAndRefusals(t *testing.T) {
	t.Parallel()

	for profile, want := range map[string]string{
		"":                     "no-store",
		"public, max-age=3600": "no-store",
		"private, max-age=60":  "private, max-age=60",
		"No-Cache":             "No-Cache",
	} {
		t.Run(profile, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				cfg := decideConfig(utgard.Block)
				if profile != "" {
					cfg.Profile.Headers = map[string]string{"Cache-Control": profile}
				}

				handler := newEngine(t, cfg).Middleware(teapot())
				first := list(t, handler, settingsPath, nil).Data[0]

				assertCacheControl(t, handler, settingsPath+"/"+text(t, first, "id"), "alice", want)
				assertCacheControl(t, handler, settingsPath, "alice", profile)
				assertStatus(t, handler, realPath, as("mallory", leakedKey(t, handler)), http.StatusTeapot)
				assertCacheControl(t, handler, realPath, "alice", "")
				assertCacheControl(t, handler, realPath, "mallory", want)
				assertCacheControl(t, handler, usersPath, "mallory", want)
			})
		})
	}
}

func TestCachesDoNotStoreTraps(t *testing.T) {
	t.Parallel()

	cfg := trapConfig(func(w http.ResponseWriter, _ *http.Request, _ utgard.TrapContext) { reply(t, w, "{}") })
	assertCacheControl(t, newEngine(t, cfg).Middleware(unreachable(t)), trapPath, "alice", "no-store")
}

func assertCacheControl(t *testing.T, handler http.Handler, path, client, want string) {
	t.Helper()

	got := do(handler, http.MethodGet, path, as(client, "")).Header().Get("Cache-Control")
	if got != want {
		t.Errorf("GET %s as %s: Cache-Control %q, want %q", path, client, got, want)
	}
}
