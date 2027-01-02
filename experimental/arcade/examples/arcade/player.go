package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/bpradana/utgard/experimental/arcade/internal/blocks"
	"github.com/bpradana/utgard/experimental/arcade/internal/bot"
)

const pause = 200 * time.Millisecond // The arcade allows 5 requests in a second.

var errLost = errors.New("the game ended without a key")

// player knows only what the server answers.
type player struct {
	client  *http.Client
	address string
	output  *log.Logger
}

type move struct {
	Session string        `json:"session"`
	Moves   []blocks.Move `json:"moves"`
}

type answer struct {
	Status  string   `json:"status"`
	Session string   `json:"session"`
	Key     string   `json:"key"`
	Lines   int      `json:"lines"`
	Board   []string `json:"board"`
	Piece   string   `json:"piece"`
	Next    []string `json:"next"`
}

func (p player) win(ctx context.Context) (string, error) {
	current, err := p.post(ctx, gamePath+"/sessions", move{})
	if err != nil {
		return "", err
	}

	requests := 1

	for ; current.Status == "playing"; requests++ {
		time.Sleep(pause)

		moves, err := bot.FromAnswer(current.Board, append([]string{current.Piece}, current.Next...))
		if err != nil {
			return "", fmt.Errorf("plan moves: %w", err)
		}

		current, err = p.post(ctx, gamePath+"/moves", move{Session: current.Session, Moves: moves})
		if err != nil {
			return "", err
		}
	}

	if current.Key == "" {
		return "", errLost
	}

	p.output.Printf("%s\n%s after %d lines and %d requests", strings.Join(current.Board, "\n"), current.Status,
		current.Lines, requests)

	return current.Key, nil
}

func (p player) use(ctx context.Context, key string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.address+exportsPath, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	request.Header.Set("Authorization", "Bearer "+key)

	response, err := p.client.Do(request)
	if err != nil {
		return fmt.Errorf("use key: %w", err)
	}

	p.output.Printf("GET %s with the key: %d", exportsPath, response.StatusCode)

	return errors.Join(response.Body.Close())
}

func (p player) post(ctx context.Context, path string, content move) (answer, error) {
	body, err := json.Marshal(content)
	if err != nil {
		return answer{}, fmt.Errorf("encode request: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.address+path, bytes.NewReader(body))
	if err != nil {
		return answer{}, fmt.Errorf("create request: %w", err)
	}

	response, err := p.client.Do(request)
	if err != nil {
		return answer{}, fmt.Errorf("play: %w", err)
	}

	var got answer

	err = errors.Join(json.NewDecoder(response.Body).Decode(&got), response.Body.Close())
	if err != nil {
		return answer{}, fmt.Errorf("read answer: %w", err)
	}

	return got, nil
}
