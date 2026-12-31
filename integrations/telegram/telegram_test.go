package telegram

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

type mock func(*http.Request) (*http.Response, error)

func (m mock) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }

func TestSend(t *testing.T) {
	c, err := New(Config{ChatID: "123", BotToken: "123:test", MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	c.http.Transport = mock(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()

		if !strings.Contains(string(body), "Deep exploration") || strings.Contains(string(body), "secret") {
			t.Fatal(string(body))
		}

		status := 429
		reply := `{"parameters":{"retry_after":1}}`

		if calls == 2 {
			status = 200
			reply = `{"ok":true}`
		}

		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})

	start := time.Now()
	if err = c.Send(t.Context(), alerts.Alert{Kind: "deep", Event: hp.Event{UserAgent: "artex/1.0 secret"}}); err != nil || calls != 2 || time.Since(start) < time.Second {
		t.Fatal("retry", err)
	}

	c.http.Transport = mock(func(r *http.Request) (*http.Response, error) { return nil, errors.New(r.URL.String()) })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err = c.Send(ctx, alerts.Alert{}); err == nil || strings.Contains(err.Error(), "123:test") {
		t.Fatal("unsafe error")
	}
}
