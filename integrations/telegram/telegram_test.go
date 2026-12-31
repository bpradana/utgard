package telegram

import (
	"context"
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
	t.Parallel()

	client, err := New(Config{ChatID: "123", BotToken: "123:test", MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	client.http.Transport = mock(func(r *http.Request) (*http.Response, error) {
		calls++

		checkBody(t, r)

		status := 429
		reply := `{"parameters":{"retry_after":1}}`

		if calls == 2 {
			status = 200
			reply = `{"ok":true}`
		}

		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})

	start := time.Now()

	err = client.Send(t.Context(), alerts.Alert{Kind: "deep", Event: hp.Event{UserAgent: "artex/1.0 secret"}})
	if err != nil || calls != 2 || time.Since(start) < time.Second {
		t.Fatal("retry", err)
	}

	client.http.Transport = mock(func(r *http.Request) (*http.Response, error) {
		return nil, deliveryError(r.URL.String())
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err = client.Send(ctx, alerts.Alert{})
	if err == nil || strings.Contains(err.Error(), "123:test") {
		t.Fatal("unsafe error")
	}
}

func checkBody(t *testing.T, r *http.Request) {
	t.Helper()

	body, err := io.ReadAll(r.Body)

	closeErr := r.Body.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}

	if !strings.Contains(string(body), "Deep exploration") || strings.Contains(string(body), "secret") {
		t.Fatal(string(body))
	}
}

type failedClose struct{ io.Reader }

func (failedClose) Close() error { return deliveryError("close failed") }

func TestAcknowledgedDelivery(t *testing.T) {
	t.Parallel()

	response := &http.Response{StatusCode: http.StatusOK, Body: failedClose{strings.NewReader(`{"ok":true}`)}}

	delay, err := checkResponse(response, time.Second)
	if delay != 0 || err != nil {
		t.Fatal(delay, err)
	}
}
