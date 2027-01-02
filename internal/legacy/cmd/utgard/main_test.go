package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		args string
		want string
	}{
		{"audit --all --strict --seed ci", "0 findings"},
		{"organization --seed demo --json", `"emailDomain":"example.invalid"`},
		{"init sample", `"name": "sample"`},
		{"graph --preset enterprise", "organizations_companies -->|related| hr_employees"},
		{"diagnostics --shape result --seed demo --json", `"shape":"result"`},
		{"--help", "Available Commands:"},
		{"help simulate", "--steps"},
		{"version", "utgard " + version()},
		{"--version", "utgard " + version()},
		{"routes --continuation records --json", "/api/records/{ref}"},
		{"validate ../../examples/custom --scenario library --json", `["library"]`},
		{"simulate --scenario messaging --steps 2 --seed ci --json", `"steps":2`},
		{"simulate --steps 3 --json", `"entry":"/api/v0/openapi.json"`},
		{"simulate --catalog --scenario messaging --steps 3 --json", `"entry":"/api/messaging"`},
		{"preview --scenario messaging --seed demo", `"conversations"`},
		{"completion", "__start_utgard"},
		{"completion zsh", "#compdef utgard"},
	} {
		t.Run(tt.args, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			root := newRoot()
			root.SetOut(&out)
			root.SetArgs(strings.Fields(tt.args))

			err := root.Execute()
			if err != nil || !strings.Contains(out.String(), tt.want) {
				t.Fatalf("unexpected output %q, error %v", out.String()[:min(150, out.Len())], err)
			}
		})
	}
}

func TestInvalidCLI(t *testing.T) {
	t.Parallel()

	for _, args := range []string{
		"init", "list extra", "unknown", "completion invalid",
		"serve --seed demo", "simulate --steps 0", "routes --unknown",
	} {
		err := run(strings.Fields(args))
		if err == nil {
			t.Error(args)
		}
	}
}
