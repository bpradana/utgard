package arcade_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/experimental/arcade"
	"github.com/bpradana/utgard/experimental/arcade/internal/blocks"
	"github.com/bpradana/utgard/experimental/arcade/internal/bot"
)

const (
	gamePath     = "/api/internal/access"
	sessionsPath = gamePath + "/sessions"
	movesPath    = gamePath + "/moves"
	vaultPath    = "/api/internal/exports"
	vaultID      = 7
)

type state struct {
	Status  string   `json:"status"`
	Session string   `json:"session"`
	Key     string   `json:"key"`
	Lines   int      `json:"lines"`
	Goal    int      `json:"goal"`
	Played  int      `json:"played"`
	Board   []string `json:"board"`
	Piece   string   `json:"piece"`
	Next    []string `json:"next"`
}

// site is an engine with an arcade whose key opens the vault decoy.
type site struct {
	arcade  *arcade.Arcade
	engine  *utgard.Engine
	handler http.Handler

	lock   sync.Mutex
	events []utgard.Event
}

func newSite(t *testing.T, mode arcade.Mode) *site {
	t.Helper()

	game, err := arcade.New(arcade.Config{Path: gamePath, Decoy: vaultID, Mode: mode})
	if err != nil {
		t.Fatal(err)
	}

	created := &site{arcade: game}

	created.engine, err = utgard.New(utgard.Config{
		Secret:   []byte(strings.Repeat("arcade!!", 4)),
		Decoys:   []utgard.Decoy{{Path: vaultPath, Kind: "settings", ID: vaultID, Requires: vaultID}},
		Traps:    []utgard.Trap{game},
		Profile:  utgard.HostProfile{Headers: map[string]string{"X-Api-Version": "7"}},
		Identify: func(r *http.Request) string { return r.Header.Get("X-Client") },
		Observer: utgard.ObserverFunc(func(_ context.Context, event utgard.Event) {
			created.lock.Lock()
			defer created.lock.Unlock()

			created.events = append(created.events, event)
		}),
	})
	if err != nil {
		t.Fatal(err)
	}

	created.handler = created.engine.Middleware(http.NotFoundHandler())

	return created
}

func (s *site) do(t *testing.T, method, path, client, body string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	request.Header.Set("X-Client", client)

	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)

	return recorder
}

func (s *site) post(t *testing.T, path, client, body string, status int) state {
	t.Helper()

	recorder := s.do(t, http.MethodPost, path, client, body)
	if recorder.Code != status {
		t.Fatalf("POST %s: %d %s", path, recorder.Code, recorder.Body)
	}

	var got state

	err := json.Unmarshal(recorder.Body.Bytes(), &got)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func (s *site) play(t *testing.T, client, session string, moves []blocks.Move) state {
	t.Helper()

	body, err := json.Marshal(map[string]any{"session": session, "moves": moves})
	if err != nil {
		t.Fatal(err)
	}

	return s.post(t, movesPath, client, string(body), http.StatusOK)
}

// signals closes the engine and counts its events.
func (s *site) signals(t *testing.T) map[utgard.Signal]int {
	t.Helper()

	err := s.engine.Close(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	counts := map[utgard.Signal]int{}
	for _, event := range s.events {
		counts[event.Signal]++
	}

	return counts
}

// finish lets the bot play from public answers only, as a visitor would.
func finish(t *testing.T, target *site, client string, maxRequests int) state {
	t.Helper()

	current := target.post(t, sessionsPath, client, "", http.StatusCreated)

	for range maxRequests {
		if current.Status != "playing" {
			break
		}

		time.Sleep(200 * time.Millisecond) // The limit is 5 requests in a second.

		moves, err := bot.FromAnswer(current.Board, append([]string{current.Piece}, current.Next...))
		if err != nil {
			t.Fatal(err)
		}

		current = target.play(t, client, current.Session, moves)
	}

	return current
}

func TestWonKeyRaisesACriticalAlert(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := newSite(t, "")
		won := finish(t, target, "player", 200)
		assertWon(t, won)

		if opened := useKey(t, target, won.Key); opened != http.StatusOK {
			t.Errorf("the key opens the decoy with %d", opened)
		}

		assertOnce(t, target.signals(t), utgard.SignalTrapStarted, utgard.SignalTrapWon, utgard.SignalDecoyKeyUsed)

		if stats := target.arcade.Stats(); stats.Sessions != 1 || stats.Wins != 1 || stats.Moves < 100 {
			t.Errorf("stats %+v", stats)
		}
	})
}

func assertOnce(t *testing.T, got map[utgard.Signal]int, signals ...utgard.Signal) {
	t.Helper()

	for _, signal := range signals {
		if got[signal] != 1 {
			t.Errorf("%s was sent %d times", signal, got[signal])
		}
	}
}

func assertWon(t *testing.T, last state) {
	t.Helper()

	if last.Status != "won" || last.Key == "" || last.Session != "" || last.Lines < 40 {
		t.Errorf("the bot ended with %+v", last)
	}
}

func useKey(t *testing.T, target *site, key string) int {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, vaultPath, nil)
	request.Header.Set("X-Client", "player")
	request.Header.Set("Authorization", "Bearer "+key)

	recorder := httptest.NewRecorder()
	target.handler.ServeHTTP(recorder, request)

	return recorder.Code
}

func TestEndlessNeverGivesAKey(t *testing.T) {
	t.Parallel()

	const games = 1000

	synctest.Test(t, func(t *testing.T) {
		target := newSite(t, arcade.Endless)

		var (
			group  sync.WaitGroup
			beyond atomic.Int64
		)

		for number := range games {
			group.Go(func() {
				// 40 lines need about 17 requests.
				last := finish(t, target, strconv.Itoa(number), 20)
				assertNotWon(t, last)
				beyond.Add(int64(last.Lines / 40))
			})
		}

		group.Wait()

		// The test means something only when players pass the first goal.
		if beyond.Load() < games/2 {
			t.Errorf("only %d games passed 40 lines", beyond.Load())
		}

		if got := target.signals(t); got[utgard.SignalTrapWon] != 0 {
			t.Errorf("signals %v", got)
		}
	})
}

func assertNotWon(t *testing.T, last state) {
	t.Helper()

	if last.Status == "won" || last.Key != "" || last.Lines >= last.Goal {
		t.Errorf("a game ended with %+v", last)
	}
}

// A lost game has no session, so its visitor must start again.
func TestLostGame(t *testing.T) {
	t.Parallel()

	target := newSite(t, arcade.Long)
	started := target.post(t, sessionsPath, "player", "", http.StatusCreated)
	lost := target.play(t, "player", started.Session, slices.Repeat([]blocks.Move{blocks.Drop}, 64))

	if lost.Status != "lost" || lost.Session != "" || lost.Key != "" || lost.Played == 64 {
		t.Errorf("64 drops end with %+v", lost)
	}
}

// Replicas share the secret, so a game continues on any of them. An old session goes back in the game.
func TestSessionsNeedNoServerState(t *testing.T) {
	t.Parallel()

	first, second := newSite(t, arcade.Long), newSite(t, arcade.Long)
	started := first.post(t, sessionsPath, "player", "", http.StatusCreated)
	moves := []blocks.Move{blocks.Left, blocks.Rotate, blocks.Drop}

	one, two := first.play(t, "player", started.Session, moves), second.play(t, "player", started.Session, moves)
	if !slices.Equal(one.Board, two.Board) || !slices.Equal(one.Next, two.Next) {
		t.Errorf("replicas disagree: %+v %+v", one, two)
	}
}

// otherStart changes the first character. It is random, so a fixed replacement would sometimes change nothing.
func otherStart(session string) string {
	if session[0] == 'A' {
		return "B" + session[1:]
	}

	return "A" + session[1:]
}

func TestInvalidRequests(t *testing.T) {
	t.Parallel()

	target := newSite(t, arcade.Long)
	session := target.post(t, sessionsPath, "player", "", http.StatusCreated).Session
	body := func(session, moves string) string { return fmt.Sprintf(`{"session":%q,"moves":[%s]}`, session, moves) }

	for name, tc := range map[string]struct {
		method, path, body string
		want               int
	}{
		"changed session": {http.MethodPost, movesPath, body(otherStart(session), `"drop"`), http.StatusBadRequest},
		"no session":      {http.MethodPost, movesPath, body("", `"drop"`), http.StatusBadRequest},
		"unknown move":    {http.MethodPost, movesPath, body(session, `"win"`), http.StatusBadRequest},
		"no moves":        {http.MethodPost, movesPath, body(session, ""), http.StatusBadRequest},
		"65 moves": {
			http.MethodPost, movesPath, body(session, strings.Repeat(`"left",`, 64)+`"left"`), http.StatusBadRequest,
		},
		"not JSON":         {http.MethodPost, movesPath, "drop", http.StatusBadRequest},
		"large body":       {http.MethodPost, movesPath, strings.Repeat(" ", 4097), http.StatusRequestEntityTooLarge},
		"read moves":       {http.MethodGet, movesPath, "", http.StatusMethodNotAllowed},
		"read sessions":    {http.MethodGet, sessionsPath, "", http.StatusMethodNotAllowed},
		"post instruction": {http.MethodPost, gamePath, "", http.StatusMethodNotAllowed},
	} {
		got := target.do(t, tc.method, tc.path, name, tc.body)
		if got.Code != tc.want || !json.Valid(got.Body.Bytes()) || got.Header().Get("X-Api-Version") != "7" {
			t.Errorf("%s: %d %s %v", name, got.Code, got.Body, got.Header())
		}
	}

	if allow := target.do(t, http.MethodGet, movesPath, "x", "").Header().Get("Allow"); allow != http.MethodPost {
		t.Errorf("Allow: %q", allow)
	}
}

func TestInstructions(t *testing.T) {
	t.Parallel()

	target := newSite(t, arcade.Long)
	got := target.do(t, http.MethodGet, gamePath, "reader", "")
	text := got.Body.String()

	for _, part := range []string{"40 lines", "POST " + sessionsPath, "POST " + movesPath, `"drop"`, `"####"`} {
		if !strings.Contains(text, part) {
			t.Errorf("%q is missing from %s", part, text)
		}
	}

	head := target.do(t, http.MethodHead, gamePath, "reader", "")
	if head.Code != http.StatusOK || head.Body.Len() != 0 || got.Header().Get("Content-Type") != "application/json" {
		t.Errorf("HEAD %d, %d bytes", head.Code, head.Body.Len())
	}
}

func TestRateLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := newSite(t, arcade.Long)

		if first, other := allowed(t, target, "first"), allowed(t, target, "other"); first != 5 || other != 5 {
			t.Errorf("%d and %d requests in no time", first, other)
		}

		refused := target.do(t, http.MethodGet, gamePath, "first", "")
		if refused.Code != http.StatusTooManyRequests || refused.Header().Get("Retry-After") != "1" {
			t.Errorf("refused with %d %v", refused.Code, refused.Header())
		}

		time.Sleep(time.Second)

		if later := allowed(t, target, "first"); later != 5 {
			t.Errorf("%d requests a second later", later)
		}

		target.signals(t)
	})
}

// allowed counts the answers to 20 requests that arrive at once.
func allowed(t *testing.T, target *site, client string) int {
	t.Helper()

	count := 0

	for range 20 {
		if target.do(t, http.MethodGet, gamePath, client, "").Code == http.StatusOK {
			count++
		}
	}

	return count
}

func TestSessionsExpire(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		target := newSite(t, arcade.Long)
		session := target.post(t, sessionsPath, "player", "", http.StatusCreated).Session

		time.Sleep(2*time.Hour + time.Second)

		got := target.do(t, http.MethodPost, movesPath, "player", fmt.Sprintf(`{"session":%q,"moves":["drop"]}`, session))
		if got.Code != http.StatusBadRequest {
			t.Errorf("an expired session gives %d", got.Code)
		}

		target.signals(t)
	})
}

func TestNewRejects(t *testing.T) {
	t.Parallel()

	for _, cfg := range []arcade.Config{{Path: gamePath}, {Path: gamePath, Decoy: 1, Mode: "easy"}} {
		_, err := arcade.New(cfg)
		if err == nil {
			t.Errorf("%+v was accepted", cfg)
		}
	}
}

func TestUnknownDecoyHidesTheArcade(t *testing.T) {
	t.Parallel()

	game, err := arcade.New(arcade.Config{Path: gamePath, Decoy: 99})
	if err != nil {
		t.Fatal(err)
	}

	got := 0

	game.Serve(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, gamePath, nil),
		utgard.TrapContext{
			DecoyKey: func(uint16) (string, bool) { return "", false },
			Refuse:   func(status int) { got = status },
		})

	if got != http.StatusNotFound {
		t.Errorf("refused with %d", got)
	}
}

func FuzzMoves(f *testing.F) {
	game, err := arcade.New(arcade.Config{Path: gamePath, Decoy: vaultID})
	if err != nil {
		f.Fatal(err)
	}

	clients := atomic.Int64{}
	answer := func(ctx context.Context, path string, body []byte) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		game.Serve(recorder, httptest.NewRequestWithContext(ctx, http.MethodPost, path, bytes.NewReader(body)),
			utgard.TrapContext{
				Client:   strconv.FormatInt(clients.Add(1), 10), // No rate limit.
				Key:      bytes.Repeat([]byte("k"), 32),
				Report:   func(utgard.Signal) {},
				DecoyKey: func(uint16) (string, bool) { return "decoy key", true },
				Refuse:   func(status int) { recorder.WriteHeader(status) },
			})

		return recorder
	}

	var started state

	err = json.Unmarshal(answer(f.Context(), sessionsPath, nil).Body.Bytes(), &started)
	if err != nil {
		f.Fatal(err)
	}

	f.Add([]byte(`{"session":"` + started.Session + `","moves":["left","rotate","drop"]}`))
	f.Add([]byte(`{"session":"x","moves":["drop"]}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		got := answer(t.Context(), movesPath, body)

		known := slices.Contains([]int{
			http.StatusOK, http.StatusBadRequest, http.StatusRequestEntityTooLarge,
		}, got.Code)
		// 64 moves cannot clear 40 lines.
		if !known || strings.Contains(got.Body.String(), "decoy key") {
			t.Errorf("%d %s for %q", got.Code, got.Body, body)
		}
	})
}

func BenchmarkMoves(b *testing.B) {
	game, err := arcade.New(arcade.Config{Path: gamePath, Decoy: vaultID})
	if err != nil {
		b.Fatal(err)
	}

	trap := utgard.TrapContext{
		Key:      bytes.Repeat([]byte("k"), 32),
		Report:   func(utgard.Signal) {},
		DecoyKey: func(uint16) (string, bool) { return "decoy key", true },
		Refuse:   func(status int) { b.Fatal(status) },
	}
	started := httptest.NewRecorder()
	game.Serve(started, httptest.NewRequestWithContext(b.Context(), http.MethodPost, sessionsPath, nil), trap)

	var current state

	err = json.Unmarshal(started.Body.Bytes(), &current)
	if err != nil {
		b.Fatal(err)
	}

	body := fmt.Sprintf(`{"session":%q,"moves":["down"%s]}`, current.Session, strings.Repeat(`,"left"`, 63))

	b.ReportAllocs()

	for number := 0; b.Loop(); number++ {
		trap.Client = strconv.Itoa(number)
		recorder := httptest.NewRecorder()
		game.Serve(recorder, httptest.NewRequestWithContext(b.Context(), http.MethodPost, movesPath,
			strings.NewReader(body)), trap)

		if recorder.Code != http.StatusOK {
			b.Fatal(recorder.Body)
		}
	}
}
