package arcade

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/bpradana/utgard/experimental/arcade/internal/blocks"
)

func TestTokens(t *testing.T) {
	t.Parallel()

	now := time.Unix(1_800_000_000, 0)
	key, other := bytes.Repeat([]byte("k"), 32), bytes.Repeat([]byte("o"), 32)
	game := blocks.New(42)
	game.Play(blocks.Drop)

	token, err := seal(key, game, now)
	if err != nil || len(token) >= 2048 {
		t.Fatalf("%d characters, %v", len(token), err)
	}

	again, err := seal(key, game, now)
	if err != nil || again == token {
		t.Errorf("two tokens are equal, %v", err)
	}

	got, err := open(key, token, now.Add(tokenLifetime))
	if err != nil || got != game {
		t.Errorf("opened %+v, %v", got, err)
	}

	assertRefused(t, key, token, now.Add(tokenLifetime+time.Second), errExpired)
	assertRefused(t, other, token, now, errToken)
}

func assertRefused(t *testing.T, key []byte, token string, now time.Time, want error) {
	t.Helper()

	_, err := open(key, token, now)
	if !errors.Is(err, want) {
		t.Errorf("open = %v, want %v", err, want)
	}
}

// FuzzToken seals one game only, so every accepted token must open to it. The nonce is random, so other processes of
// the fuzzer add their own valid tokens.
func FuzzToken(f *testing.F) {
	now := time.Now()
	key := bytes.Repeat([]byte("k"), 32)
	game := blocks.New(1)

	token, err := seal(key, game, now)
	if err != nil {
		f.Fatal(err)
	}

	f.Add(token)
	f.Add("")
	f.Add(token[1:])
	f.Add(token + "=")
	f.Add("A" + token[1:])
	f.Fuzz(func(t *testing.T, changed string) {
		got, err := open(key, changed, now)
		if err == nil && got != game {
			t.Errorf("open(%q) = %+v", changed, got)
		}
	})
}
