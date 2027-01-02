package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bpradana/utgard"
)

const learnName = "learn"

func TestLearnWritesAProfile(t *testing.T) {
	t.Parallel()

	sample := filepath.Join(t.TempDir(), "missing.http")

	const response = "HTTP/1.1 404 Not Found\nContent-Type: text/plain\nX-Trace: 1\n\nno such page\n"

	err := os.WriteFile(sample, []byte(response), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var output, notes bytes.Buffer

	root := newRoot()
	root.SetArgs([]string{learnName, sample})
	root.SetOut(&output)
	root.SetErr(&notes)

	err = root.Execute()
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

func TestStrictLeavesUnusualNamesOut(t *testing.T) {
	t.Parallel()

	sample := filepath.Join(t.TempDir(), "missing.http")

	const response = "HTTP/1.1 404 Not Found\nContent-Type: application/json\n\n" + `{"message":"x","alice":1}`

	err := os.WriteFile(sample, []byte(response), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{learnName, sample}, {learnName, "--strict", sample}} {
		var output bytes.Buffer

		root := newRoot()
		root.SetArgs(args)
		root.SetOut(&output)
		root.SetErr(io.Discard)

		err = root.Execute()
		if err != nil || strings.Contains(output.String(), "alice") == (len(args) == 3) {
			t.Errorf("%q: %s, %v", args, &output, err)
		}
	}
}

func TestRunRejects(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"serve"}, {learnName}, {learnName, "missing.http"}} {
		root := newRoot()
		root.SetArgs(args)
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)

		err := root.Execute()
		if err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
