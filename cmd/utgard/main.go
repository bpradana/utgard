// Command utgard previews scenarios without application infrastructure.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	"time"

	"github.com/spf13/cobra"

	hp "github.com/bpradana/utgard"
)

// releaseVersion is set by the binary release build. Go install supplies module metadata.
var releaseVersion string

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	root := newRoot()
	root.SetOut(os.Stdout)
	root.SetArgs(args)

	return root.Execute()
}

func version() string {
	if releaseVersion != "" {
		return releaseVersion
	}

	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}

	return "(devel)"
}

func newRoot() *cobra.Command {
	root := &cobra.Command{Use: "utgard", Short: "Early-warning deception for Go APIs", Version: version(), SilenceErrors: true, SilenceUsage: true}
	root.SetVersionTemplate("utgard {{.Version}}\n")
	root.AddCommand(
		&cobra.Command{Use: "version", Short: "Print the build version", Args: cobra.NoArgs, Run: func(c *cobra.Command, _ []string) { c.Println("utgard", root.Version) }},
		&cobra.Command{Use: "schema", Short: "Print the scenario JSON Schema", Args: cobra.NoArgs, Run: func(c *cobra.Command, _ []string) { c.Println(hp.Schema()) }},
		&cobra.Command{Use: "init NAME", Short: "Create a starter scenario", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error { return hp.Init(args[0]) }},
		&cobra.Command{Use: "completion [bash|zsh|fish|powershell]", Short: "Generate shell completion (default bash)", Args: cobra.MaximumNArgs(1), RunE: completion},
	)

	for _, spec := range []struct{ use, short string }{
		{"list", "List selected scenarios"},
		{"generators", "List available field generators"},
		{"validate [directory]", "Validate scenarios"},
		{"graph", "Print Mermaid resource graphs"},
		{"routes", "List reserved paths"},
		{"preview", "Render a sample record"},
		{"simulate", "Follow generated links in memory"},
		{"benchmark", "Measure in-memory record generation"},
		{"serve", "Serve local previews on 127.0.0.1:9080"},
	} {
		root.AddCommand(scenarioCommand(spec.use, spec.short))
	}

	return root
}

func completion(c *cobra.Command, args []string) error {
	shell := "bash"
	if len(args) > 0 {
		shell = args[0]
	}

	out := c.OutOrStdout()

	switch shell {
	case "bash":
		return c.Root().GenBashCompletionV2(out, true)
	case "zsh":
		return c.Root().GenZshCompletion(out)
	case "fish":
		return c.Root().GenFishCompletion(out, true)
	case "powershell":
		return c.Root().GenPowerShellCompletionWithDesc(out)
	default:
		return fmt.Errorf("unsupported shell %q", shell)
	}
}

type options struct {
	scenario, continuation, preset, dir, seed string
	steps                                     int
	machine                                   bool
}

func scenarioCommand(use, short string) *cobra.Command {
	o := &options{steps: 100}

	c := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, RunE: o.execute}
	if c.Name() == "validate" {
		c.Args = cobra.MaximumNArgs(1)
	}

	f := c.Flags()
	f.StringVar(&o.scenario, "scenario", "", "single scenario")
	f.StringVar(&o.continuation, "continuation", "v0/resources", "relative continuation path")
	f.StringVar(&o.preset, "preset", "all", "scenario preset")
	f.StringVar(&o.dir, "dir", "", "custom scenario directory")
	f.Bool("all", true, "select all scenarios by default")

	switch c.Name() {
	case "simulate", "benchmark", "preview", "serve":
		f.StringVar(&o.seed, "seed", "", "reproducible preview or simulation seed (unavailable for serve)")
	}

	if c.Name() != "serve" {
		f.BoolVar(&o.machine, "json", false, "JSON output")
	}

	if c.Name() == "simulate" || c.Name() == "benchmark" || c.Name() == "preview" {
		f.IntVar(&o.steps, "steps", 100, "steps per scenario")
	}

	return c
}

func (o *options) execute(c *cobra.Command, args []string) error {
	cmd := c.Name()
	if cmd == "validate" && len(args) > 0 {
		o.dir = args[0]
	}

	if o.steps < 1 || o.steps > 1000000 {
		return fmt.Errorf("steps must be 1..1000000")
	}

	secret := make([]byte, 32)
	rand.Read(secret)

	opts := []hp.Option{hp.WithSecret(string(secret)), hp.WithPreset(o.preset), hp.WithContinuationPath(o.continuation)}
	if o.dir != "" {
		opts = append(opts, hp.WithScenarioFS(os.DirFS(o.dir)))
	}

	if o.scenario != "" {
		opts = append(opts, hp.WithScenarios(o.scenario))
	}

	if o.seed != "" {
		if cmd == "serve" {
			return fmt.Errorf("server requires random journeys")
		}

		key := sha256.Sum256([]byte(o.seed))
		opts = append(opts, hp.WithSecret(string(key[:])), hp.WithPreviewSeed(o.seed))
	}

	e, err := hp.New(opts...)
	if err != nil {
		return err
	}

	show := func(v any) {
		if o.machine {
			_ = json.NewEncoder(c.OutOrStdout()).Encode(v)
		} else {
			c.Println(v)
		}
	}

	switch cmd {
	case "list", "validate":
		show(e.Scenarios())
	case "generators":
		show(e.Generators())
	case "routes":
		show(e.Routes())
	case "graph":
		for _, name := range e.Scenarios() {
			show(e.Graph(name))
		}
	case "serve":
		srv := http.Server{Addr: "127.0.0.1:9080", Handler: e, ReadHeaderTimeout: 5 * time.Second}
		return srv.ListenAndServe()
	case "preview", "simulate", "benchmark":
		for _, name := range e.Scenarios() {
			a, err := hp.New(append(opts, hp.WithScenarios(name), hp.WithBudget(hp.Budget{RequestsPerSecond: 1000000, Burst: 1000000, MaxConcurrency: 1, MaxResponseBytes: 8192}))...)
			if err != nil {
				return err
			}

			p := "/api/admin"
			start := time.Now()
			total := 0

			for i := 0; i < o.steps; i++ {
				resp, ok := a.Handle(c.Context(), hp.Request{Method: "GET", Path: p})
				if !ok || resp.Status != 200 {
					return fmt.Errorf("%s step %d: status %d", name, i, resp.Status)
				}

				if cmd == "preview" {
					c.Println(string(resp.Body))
					break
				}

				total += len(resp.Body)

				var r hp.Record
				if err := json.Unmarshal(resp.Body, &r); err != nil {
					return err
				}

				p = r.Links["next"]
				if i%2 == 1 {
					for _, key := range slices.Sorted(maps.Keys(r.Links)) {
						u := r.Links[key]
						if key != "next" {
							p = u
							break
						}
					}
				}
			}

			if cmd != "preview" {
				show(map[string]any{"scenario": name, "steps": o.steps, "bytes": total, "elapsed": time.Since(start).String()})
			}
		}
	}

	return nil
}
