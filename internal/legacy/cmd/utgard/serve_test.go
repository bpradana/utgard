package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	hp "github.com/bpradana/utgard/internal/legacy"
)

func TestObservation(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	opts, worker, err := observation(&output)
	if err != nil {
		t.Fatal(err)
	}

	engine, err := hp.New(append(opts, hp.WithWarningHandler(nil), hp.WithSecret(strings.Repeat("a",
		32)), hp.WithRoutes("admin"), hp.WithScenarios("messaging"))...)
	if err != nil {
		t.Fatal(err)
	}

	worker.Start()

	get := func(path, who string) hp.Record {
		t.Helper()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path+"?secret=hidden-test", nil)
		req.Header.Set("X-Demo-Client", who)
		req.Header.Set("User-Agent", "hidden-test")

		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		var record hp.Record
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &record) != nil {
			t.Fatal(rec.Code)
		}

		return record
	}
	link := get("/api/admin", "alice").Links["messages"]
	get(link, "alice")
	get(link, "alice")
	get(link, "bob")

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	err = worker.Close(ctx)
	if err != nil {
		t.Fatal(err)
	}

	checkPreview(t, &output, link, engine)
}

func checkPreview(t *testing.T, output *bytes.Buffer, link string, engine *hp.Engine) {
	t.Helper()

	if strings.Contains(output.String(), link) || strings.Contains(output.String(), "hidden-test") ||
		strings.Contains(output.String(), "demo-alice") {
		t.Fatal("leaked request data")
	}

	checkCounts(t, output, engine)
}

func checkCounts(t *testing.T, output *bytes.Buffer, engine *hp.Engine) {
	t.Helper()

	var events, discoveries int

	follows := map[string]int{}

	for line := range bytes.SplitSeq(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		var value struct {
			Msg    string `json:"msg"`
			Signal string `json:"signal"`
			Client string `json:"client"`
		}

		err := json.Unmarshal(line, &value)
		if err != nil {
			t.Fatal(err)
		}

		switch value.Msg {
		case "event":
			events++
		case "alert":
			switch value.Signal {
			case "first_touch":
				discoveries++
			case "first_exploration":
				follows[value.Client]++
			}
		}
	}

	checkTotals(t, events, discoveries, follows, engine, output)
}

func checkTotals(t *testing.T, events, discoveries int, follows map[string]int, engine *hp.Engine,
	output *bytes.Buffer,
) {
	t.Helper()

	if events != 4 || discoveries != 1 || follows[engine.ClientRef("demo-alice")] != 1 ||
		follows[engine.ClientRef("demo-bob")] != 1 {
		t.Fatal(output.String())
	}
}

func TestFiniteWalk(t *testing.T) {
	t.Parallel()

	if path := nextLink(map[string]string{"reviews": "/record"}, 2); path != "/record" {
		t.Fatal(path)
	}
}
