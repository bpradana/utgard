// Command utgard previews scenarios without application infrastructure.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	hp "github.com/bpradana/utgard"
)

// releaseVersion is set by the binary release build. Go install supplies module metadata.
var (
	releaseVersion string
	errAudit       = errors.New("audit failed")
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)

		if errors.Is(err, errAudit) {
			os.Exit(1)
		}

		os.Exit(2)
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
		&cobra.Command{Use: "init NAME", Short: "Print a starter scenario", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
			v, err := hp.Starter(args[0])
			if err == nil {
				c.Print(v)
			}

			return err
		}},
		&cobra.Command{Use: "completion [bash|zsh|fish|powershell]", Short: "Generate shell completion (default bash)", Args: cobra.MaximumNArgs(1), RunE: completion},
	)

	for _, spec := range []struct {
		use   string
		short string
	}{
		{"audit", "Check identities, timelines and relationships"},
		{"diagnostics", "Review deployment paths, response profile and defaults"},
		{"organization", "Show the resolved organization"},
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
	observe      bool
	shape        string
	industry     string
	deep         bool
	adaptive     bool
	catalog      bool
	strict       bool
	profile      string
	at           string
	scenario     string
	continuation string
	preset       string
	dir          string
	seed         string
	steps        int
	machine      bool
}

func scenarioCommand(use, short string) *cobra.Command {
	o := &options{steps: 100}

	c := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, RunE: o.execute}
	if c.Name() == "validate" {
		c.Args = cobra.MaximumNArgs(1)
	}

	f := c.Flags()
	f.StringVar(&o.shape, "shape", "classic", "response profile: auto, classic, data or result")
	f.StringVar(&o.industry, "profile", "", "business profile")

	if c.Name() == "serve" {
		f.BoolVar(&o.observe, "observe", false, "emit local JSON events and alerts, and accept X-Demo-Client: alice or bob")
	}

	if c.Name() == "simulate" {
		f.BoolVar(&o.adaptive, "adaptive", false, "enable per-client feedback")
		f.BoolVar(&o.catalog, "catalog", false, "create a temporary entry per scenario")
	}

	if c.Name() == "audit" {
		f.BoolVar(&o.deep, "deep", false, "audit business relationships at five dates")
		f.BoolVar(&o.strict, "strict", false, "fail on warnings")
	}

	f.StringVar(&o.profile, "organization", "", "path to an organization YAML or JSON file")
	f.StringVar(&o.at, "at", "", "reference date in UTC (YYYY-MM-DD)")
	f.StringVar(&o.scenario, "scenario", "", "single scenario")
	f.StringVar(&o.continuation, "continuation", "v0/resources", "relative continuation path")
	f.StringVar(&o.preset, "preset", "all", "scenario preset")
	f.StringVar(&o.dir, "dir", "", "custom scenario directory")
	f.Bool("all", true, "select all scenarios by default")

	switch c.Name() {
	case "diagnostics", "simulate", "benchmark", "preview", "serve", "audit", "organization":
		f.StringVar(&o.seed, "seed", "", "reproducible preview or simulation seed (unavailable for serve)")
	}

	if c.Name() != "serve" {
		f.BoolVar(&o.machine, "json", false, "JSON output")
	}

	if c.Name() == "simulate" || c.Name() == "benchmark" || c.Name() == "preview" {
		f.IntVar(&o.steps, "steps", 100, "steps per entry")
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

	opts := []hp.Option{hp.WithDefaultRoutes(), hp.WithResponseProfile(o.shape), hp.WithSecret(string(secret)), hp.WithPreset(o.preset), hp.WithOrganizationProfile(o.industry), hp.WithAdaptiveBehavior(o.adaptive), hp.WithContinuationPath(o.continuation)}
	if cmd != "serve" {
		opts = append(opts, hp.WithWarningHandler(nil))
	}

	if o.at != "" {
		at, err := time.Parse(time.DateOnly, o.at)
		if err != nil {
			return err
		}

		opts = append(opts, hp.WithReferenceTime(at))
	}

	if cmd == "simulate" {
		opts = append(opts, hp.WithJourneyReuse(0))
	}

	if cmd == "audit" && o.seed == "" {
		o.seed = "audit"
	}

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

	if o.profile != "" {
		opts = append(opts, hp.WithOrganizationFS(os.DirFS(filepath.Dir(o.profile)), filepath.Base(o.profile)))
	}

	if cmd == "serve" {
		return serve(c.Context(), c.OutOrStdout(), opts, o.observe)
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
	case "diagnostics":
		show(map[string]any{"routes": e.Routes(), "shape": e.ResponseProfile(), "warnings": e.Warnings()})
	case "organization":
		show(e.Organization())
	case "audit":
		audit := e.Audit
		if o.deep {
			audit = e.DeepAudit
		}

		report := audit()
		for i := range report.Findings {
			report.Findings[i].Seed = o.seed
		}

		if o.machine {
			show(report)
		} else {
			for _, f := range report.Findings {
				c.Printf("%s %s %s.%s.%s %s\n", f.Severity, f.Code, f.Scenario, f.Resource, f.Field, f.Message)
			}

			c.Printf("%d scenarios, %d/%d resources reachable, %d findings\n", report.Scenarios, report.Reachable, report.Resources, len(report.Findings))
		}

		for _, f := range report.Findings {
			if o.strict || f.Severity == "error" {
				return errAudit
			}
		}
	case "list", "validate":
		show(e.Scenarios())
	case "generators":
		show(e.Generators())
	case "routes":
		show(e.Routes())
	case "graph":
		show(e.Graph())
	case "preview", "simulate", "benchmark":
		if o.profile != "" {
			// Reuse the resolved profile even when its source can only be read once.
			opts[len(opts)-1] = hp.WithOrganization(e.Organization())
		}

		return o.walk(c, opts, e)
	}

	return nil
}

// Use deployment routes for simulation unless the caller requests a catalog walk.
func (o *options) walk(c *cobra.Command, opts []hp.Option, engine *hp.Engine) error {
	cmd := c.Name()

	names := engine.Scenarios()
	if cmd == "simulate" && !o.catalog {
		routes := engine.Routes()

		names = routes[:len(routes)-1]
		for i, path := range names {
			names[i] = strings.TrimPrefix(path, "/api/")
		}
	} else {
		bindings := make(map[string]string, len(names))
		for _, name := range names {
			bindings[name] = name
		}

		opts = append(opts, hp.WithRoutes(names...), hp.WithRouteScenarios(bindings))
	}

	budget := hp.DefaultBudget()
	budget.Burst = len(names) * o.steps

	if o.adaptive {
		opts = append(opts, hp.WithClientLimit(budget.Burst, budget.Burst))
	}

	a, err := hp.New(append(opts, hp.WithBudget(budget))...)
	if err != nil {
		return err
	}

	for _, name := range names {
		p := "/api/" + name
		start := time.Now()
		total := 0

		for i := 0; i < o.steps; i++ {
			var meta hp.Metadata
			if o.adaptive {
				meta.ClientID = "preview"

				if i%20 == 0 {
					p = "/api/" + name
				}
			}

			resp, ok := a.HandleWithMetadata(c.Context(), hp.Request{Method: "GET", Path: p}, meta)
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

			if resp.ContentType == "application/vnd.oai.openapi+json" {
				var doc struct {
					Paths map[string]struct {
						Get struct {
							OperationID string
						}
					}
				}
				if err := json.Unmarshal(resp.Body, &doc); err != nil {
					return err
				}

				r.Links = map[string]string{}
				for path, op := range doc.Paths {
					r.Links[op.Get.OperationID] = path
				}
			}

			p = nextLink(r.Links, i)
			if p == "" {
				// A finite collection can end without any remaining links.
				p = "/api/" + name
			}
		}

		if cmd != "preview" {
			stats := map[string]any{"entry": "/api/" + name, "steps": o.steps, "bytes": total, "elapsed": time.Since(start).String()}
			if o.machine {
				if err := json.NewEncoder(c.OutOrStdout()).Encode(stats); err != nil {
					return err
				}
			} else {
				c.Println(stats)
			}
		}
	}

	return nil
}

func nextLink(links map[string]string, step int) string {
	if step%3 == 2 && links["related"] != "" {
		return links["related"]
	}

	if step%2 == 1 || links["next"] == "" {
		for _, key := range slices.Sorted(maps.Keys(links)) {
			if key != "next" {
				return links[key]
			}
		}
	}

	return links["next"]
}
