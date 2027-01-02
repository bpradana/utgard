package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/bpradana/utgard"
)

var errNoSetting = errors.New("the settings list is empty")

// visitor behaves like an attacker who finds a key and tries it elsewhere.
type visitor struct {
	client  *http.Client
	address string
	output  *log.Logger
	alerts  <-chan utgard.Event
}

type step struct {
	path, token, text string
	alert             bool
}

func (v visitor) visit(ctx context.Context) error {
	err := v.try(ctx, step{path: servicesPath, token: "", text: "1. GET %s without a key: %d\n", alert: false})
	if err != nil {
		return err
	}

	key, err := v.findKey(ctx)
	if err != nil {
		return err
	}

	v.output.Printf("2. GET %s: 200, a setting shows an api_key\n", settingsPath)

	for _, next := range []step{
		{servicesPath, key, "3. GET %s with that key: %d\n", true},
		{ordersPath, key, "4. GET %s with that key: %d from the real application\n", true},
		{ordersPath, realToken, "5. GET %s with a real token: %d from the real application\n", false},
	} {
		err = v.try(ctx, next)
		if err != nil {
			return err
		}
	}

	return nil
}

func (v visitor) try(ctx context.Context, next step) error {
	status, _, err := v.get(ctx, next.path, next.token)
	if err != nil {
		return err
	}

	v.output.Printf(next.text, next.path, status)

	if next.alert {
		v.printAlert(<-v.alerts)
	}

	return nil
}

func (v visitor) printAlert(event utgard.Event) {
	target := "a real route by " + event.Client
	if event.Decoy != 0 {
		target = fmt.Sprintf("decoy %d by %s, status %d", event.Decoy, event.Client, event.Status)
	}

	v.output.Printf("   CRITICAL %s: key from decoy %d used on %s\n", event.Signal, event.Key.Decoy, target)
}

// findKey lists the settings and opens the first one, which shows the key.
func (v visitor) findKey(ctx context.Context) (string, error) {
	var page struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}

	err := v.decode(ctx, settingsPath, &page)
	if err != nil {
		return "", err
	}

	if len(page.Data) == 0 {
		return "", errNoSetting
	}

	var setting struct {
		APIKey string `json:"api_key"` //nolint:tagliatelle // The field name that decoys use.
	}

	err = v.decode(ctx, settingsPath+"/"+page.Data[0].ID, &setting)

	return setting.APIKey, err
}

func (v visitor) decode(ctx context.Context, path string, into any) error {
	_, body, err := v.get(ctx, path, "")
	if err != nil {
		return err
	}

	err = json.Unmarshal(body, into)
	if err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}

	return nil
}

func (v visitor) get(ctx context.Context, path, token string) (int, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.address+path, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("create request: %w", err)
	}

	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := v.client.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("get %s: %w", path, err)
	}

	body, err := io.ReadAll(response.Body)

	return response.StatusCode, body, errors.Join(err, response.Body.Close())
}
