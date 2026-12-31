package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	hp "github.com/bpradana/utgard"
)

func TestObservation(t *testing.T) {
	var output bytes.Buffer

	opts, worker, err := observation(&output)
	if err != nil {
		t.Fatal(err)
	}

	e, err := hp.New(append(opts, hp.WithWarningHandler(nil), hp.WithSecret(strings.Repeat("a", 32)), hp.WithRoutes("admin"), hp.WithScenarios("messaging"))...)
	if err != nil {
		t.Fatal(err)
	}

	worker.Start()

	get := func(path, who string) hp.Record {
		t.Helper()

		req := httptest.NewRequest("GET", path+"?secret=hidden-test", nil)
		req.Header.Set("X-Demo-Client", who)
		req.Header.Set("User-Agent", "hidden-test")

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		var r hp.Record
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &r) != nil {
			t.Fatal(rec.Code)
		}

		return r
	}
	link := get("/api/admin", "alice").Links["messages"]
	get(link, "alice")
	get(link, "alice")
	get(link, "bob")

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	if err := worker.Close(ctx); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(output.String(), link) || strings.Contains(output.String(), "hidden-test") || strings.Contains(output.String(), "demo-alice") {
		t.Fatal("leaked request data")
	}

	var events, discoveries int

	follows := map[string]int{}

	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		var v struct{ Msg, Signal, Client, Journey string }
		if err := json.Unmarshal(line, &v); err != nil {
			t.Fatal(err)
		}

		switch v.Msg {
		case "event":
			events++
		case "alert":
			switch v.Signal {
			case "first_touch":
				discoveries++
			case "first_exploration":
				follows[v.Client]++
			}
		}
	}

	if events != 4 || discoveries != 1 || follows[e.ClientRef("demo-alice")] != 1 || follows[e.ClientRef("demo-bob")] != 1 {
		t.Fatal(output.String())
	}
}

func TestFiniteWalk(t *testing.T) {
	if path := nextLink(map[string]string{"reviews": "/record"}, 2); path != "/record" {
		t.Fatal(path)
	}
}
