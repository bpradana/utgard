// Package telegram sends bounded plain-text Utgard alerts via the Bot API.
package telegram

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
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

// New validates configuration without contacting Telegram.
func New(c Config) (*Client, error) {
	if c.Timeout == 0 {
		c.Timeout = 5 * time.Second
	}

	if c.MaxAttempts == 0 {
		c.MaxAttempts = 3
	}

	if !regexp.MustCompile("^[0-9]+:[A-Za-z0-9_-]+$").MatchString(c.BotToken) || strings.TrimSpace(c.ChatID) == "" || c.ThreadID < 0 || c.Timeout < 0 || c.MaxAttempts < 1 || c.MaxAttempts > 5 {
		return nil, errors.New("invalid Telegram credentials or delivery settings")
	}

	return &Client{c, &http.Client{Timeout: c.Timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Destination returns a non-secret key for shared throttling.
func (c *Client) Destination() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d", c.cfg.ChatID, c.cfg.ThreadID))))
}

func label(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	if s == "" {
		return "Unknown"
	}

	return strings.ToUpper(s[:1]) + s[1:]
}

var product = regexp.MustCompile("^[A-Za-z0-9_.+-]{1,40}/[A-Za-z0-9_.+-]{1,20}$")

// Format renders the alert without exposing request URLs or headers.
func Format(a alerts.Alert) string {
	var title, detail string

	v := a.Event
	switch a.Kind {
	case "behavior":
		title = "Utgard — " + label(a.Reason)
		detail = fmt.Sprintf("Scenario: %s", label(v.Scenario))
	case "discovery", "honeytoken_used":
		title = "Utgard — " + label(a.Kind)
		detail = fmt.Sprintf("Scenario: %s\nJourney ID: %s", label(v.Scenario), v.Journey)
	case "deep":
		title = "🚨 Utgard — Deep exploration detected"
		agent := strings.Fields(v.UserAgent)

		ua := "Unknown"
		if len(agent) > 0 && product.MatchString(agent[0]) {
			ua = agent[0]
		}

		detail = fmt.Sprintf("Scenario: %s\nJourney ID: %s\nExploration depth: %d\nCurrent resource: %s\nUser agent: %s", label(v.Scenario), v.Journey, v.Depth, label(v.Resource), ua)
	case "traffic":
		title = "⚠️ Utgard — Sustained unusual traffic"
		detail = fmt.Sprintf("Requests: %d\nWindow: %s", a.Count, a.Window)
	case "budget":
		title = "🛡️ Utgard — Resource budget exhausted"
		detail = fmt.Sprintf("Rejected requests: %d\nReason: %s\nAggregation window: %s", a.Count, a.Reason, a.Window)
	case "failure":
		title = "🔴 Utgard — Engine failure"
		detail = fmt.Sprintf("Scenario: %s\nResource: %s\nFailure: %s", label(v.Scenario), label(v.Resource), a.Reason)
	}

	return fmt.Sprintf("%s\n\nService: %s\nEnvironment: %s\n%s\nTimestamp: %s", title, label(a.Service), label(a.Environment), detail, a.Time.Format("2006-01-02 15:04 MST"))
}

// Send performs bounded retries. Errors deliberately exclude URL and response contents.
func (c *Client) Send(ctx context.Context, a alerts.Alert) error {
	payload := map[string]any{"chat_id": c.cfg.ChatID, "text": Format(a), "link_preview_options": map[string]bool{"is_disabled": true}}
	if c.cfg.ThreadID > 0 {
		payload["message_thread_id"] = c.cfg.ThreadID
	}

	body, _ := json.Marshal(payload)
	for i := 0; i < c.cfg.MaxAttempts; i++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+c.cfg.BotToken+"/sendMessage", bytes.NewReader(body))
		if err != nil {
			return errors.New("invalid Telegram request")
		}

		req.Header.Set("Content-Type", "application/json")
		res, err := c.http.Do(req)
		delay := time.Second << i

		if err == nil {
			var reply struct {
				OK         bool
				Parameters struct {
					Retry int `json:"retry_after"`
				}
			}

			decodeErr := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&reply)

			_ = res.Body.Close()
			if res.StatusCode == 200 && decodeErr == nil && reply.OK {
				return nil
			}

			if res.StatusCode != 429 && res.StatusCode < 500 {
				return fmt.Errorf("telegram rejected delivery (%d)", res.StatusCode)
			}

			if reply.Parameters.Retry > 60 {
				break
			}

			if reply.Parameters.Retry > 0 {
				delay = max(delay, time.Duration(reply.Parameters.Retry)*time.Second)
			}
		}

		if i+1 < c.cfg.MaxAttempts {
			// #nosec G404 -- retry jitter is independent of secrets.
			delay += time.Duration(rand.IntN(250)) * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
	}

	return errors.New("telegram delivery failed")
}
