package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	err := run(t.Context(), &output)
	if err != nil {
		t.Fatal(err)
	}

	for _, part := range []string{"won after 4", "with the key: 200", "CRITICAL decoy_key_used"} {
		if !strings.Contains(output.String(), part) {
			t.Errorf("%q is missing from:\n%s", part, output.String())
		}
	}
}
