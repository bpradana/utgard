package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bpradana/utgard"
)

func TestLearnWritesAProfile(t *testing.T) {
	t.Parallel()

	sample := filepath.Join(t.TempDir(), "missing.http")

	const response = "HTTP/1.1 404 Not Found\nContent-Type: text/plain\nX-Trace: 1\n\nno such page\n"

	err := os.WriteFile(sample, []byte(response), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var output, notes bytes.Buffer

	err = run([]string{"learn", sample}, &output, log.New(&notes, "", 0))
	if err != nil {
		t.Fatal(err)
	}

	var profile utgard.HostProfile

	err = json.Unmarshal(output.Bytes(), &profile)
	if err != nil || profile.Errors[404].Body != "Not Found\n" {
		t.Errorf("unexpected profile %s, %v", &output, err)
	}

	if !strings.Contains(notes.String(), "X-Trace") {
		t.Errorf("unexpected notes %q", &notes)
	}
}

func TestRunRejects(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{nil, {"serve"}, {"learn"}, {"learn", "missing.http"}} {
		err := run(args, io.Discard, log.New(io.Discard, "", 0))
		if err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
