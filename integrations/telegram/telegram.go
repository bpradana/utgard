// Package telegram sends bounded plain-text Utgard alerts via the Bot API.
package telegram

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/bpradana/utgard/alerts"
)

// Config contains secrets. Never log this structure.
type (
	Config struct {
		BotToken    string
		ChatID      string
		ThreadID    int
		Timeout     time.Duration
		MaxAttempts int
	}

	// Client is an alerts.Notifier.
	Client struct {
		cfg  Config
		http *http.Client
	}
)

type deliveryError string

func (reason deliveryError) Error() string { return string(reason) }

func (client Config) valid() bool {
	const maxAttempts = 5

	return regexp.MustCompile("^[0-9]+:[A-Za-z0-9_-]+$").MatchString(client.BotToken) &&
		strings.TrimSpace(client.ChatID) != "" && client.ThreadID >= 0 && client.Timeout >= 0 && client.MaxAttempts >= 1 &&
		client.MaxAttempts <= maxAttempts
}

// New validates configuration without contacting Telegram.
func New(client Config) (*Client, error) {
	if client.Timeout == 0 {
		const defaultTimeout = 5 * time.Second

		client.Timeout = defaultTimeout
	}

	if client.MaxAttempts == 0 {
		client.MaxAttempts = 3
	}

	if !client.valid() {
		return nil, deliveryError("invalid Telegram credentials or delivery settings")
	}

	return &Client{
		cfg: client,
		http: &http.Client{
			Timeout: client.Timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Destination returns a non-secret key for shared throttling.
func (client *Client) Destination() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d", client.cfg.ChatID, client.cfg.ThreadID))))
}

// Send performs bounded retries. Errors deliberately exclude URL and response contents.
func (client *Client) Send(ctx context.Context, alert alerts.Alert) error {
	payload := map[string]any{
		"chat_id": client.cfg.ChatID, "text": Format(alert),
		"link_preview_options": map[string]bool{"is_disabled": true},
	}
	if client.cfg.ThreadID > 0 {
		payload["message_thread_id"] = client.cfg.ThreadID
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return deliveryError("invalid Telegram payload")
	}

	for attempt := range client.cfg.MaxAttempts {
		delay, err := client.attempt(ctx, body, time.Second<<attempt)
		if delay == 0 || attempt+1 == client.cfg.MaxAttempts {
			return err
		}

		err = waitForRetry(ctx, delay)
		if err != nil {
			return err
		}
	}

	return deliveryError("telegram delivery failed")
}

func (client *Client) attempt(ctx context.Context, body []byte, delay time.Duration) (time.Duration, error) {
	endpoint := "https://api.telegram.org/bot" + client.cfg.BotToken + "/sendMessage"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, deliveryError("invalid Telegram request")
	}

	req.Header.Set("Content-Type", "application/json")

	res, err := client.http.Do(req)
	if err != nil {
		return delay, deliveryError("telegram delivery failed")
	}

	return checkResponse(res, delay)
}

func checkResponse(res *http.Response, delay time.Duration) (time.Duration, error) {
	const maxRetrySeconds = 60

	var reply struct {
		OK         bool `json:"ok"`
		Parameters struct {
			Retry int `json:"retry_after"`
		} `json:"parameters"`
	}

	decodeErr := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&reply)

	closeErr := res.Body.Close()
	if res.StatusCode == http.StatusOK && decodeErr == nil && reply.OK {
		// An acknowledged delivery must not be retried on a transport cleanup error.
		return 0, nil
	}

	if res.StatusCode != http.StatusTooManyRequests && res.StatusCode < http.StatusInternalServerError {
		return 0, deliveryError(fmt.Sprintf("telegram rejected delivery (%d)", res.StatusCode))
	}

	if reply.Parameters.Retry > maxRetrySeconds {
		return 0, deliveryError("telegram delivery failed")
	}

	delay = max(delay, time.Duration(max(0, reply.Parameters.Retry))*time.Second)

	if closeErr != nil {
		return delay, deliveryError("close Telegram response")
	}

	return delay, deliveryError("telegram delivery failed")
}

func waitForRetry(ctx context.Context, delay time.Duration) error {
	// #nosec G404 -- retry jitter is independent of secrets.
	delay += time.Duration(rand.IntN(250)) * time.Millisecond
	select {
	case <-ctx.Done():
		return fmt.Errorf("telegram retry interrupted: %w", ctx.Err())
	case <-time.After(delay):
	}

	return nil
}
