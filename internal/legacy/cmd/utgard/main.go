// Command utgard previews scenarios without application infrastructure.
package main

import (
	"cmp"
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

	hp "github.com/bpradana/utgard/internal/legacy"
)

// releaseVersion is set by the binary release build. Go install supplies module metadata.
var releaseVersion string

type cliError string

func (reason cliError) Error() string { return string(reason) }

const (
	errAudit        = cliError("audit failed")
	maxSteps        = 1000000
	previewCommand  = "preview"
	serveCommand    = "serve"
	simulateCommand = "simulate"
	auditCommand    = "audit"
	applicationName = "utgard"
	pathPrefix      = "/api/"
)

func main() {
	err := run(os.Args[1:])
	if err != nil {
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

	return cliFailure("execute", root.Execute())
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
	root := &cobra.Command{
		Use: applicationName, Short: "Early-warning deception for Go APIs",
		Version: version(), SilenceErrors: true, SilenceUsage: true,
	}
	root.SetVersionTemplate("utgard {{.Version}}\n")
	root.AddCommand(
		&cobra.Command{
			Use: "version", Short: "Print the build version", Args: cobra.NoArgs,
			Run: func(command *cobra.Command, _ []string) { command.Println(applicationName, root.Version) },
		},
		&cobra.Command{
			Use: "schema", Short: "Print the scenario JSON Schema", Args: cobra.NoArgs,
			Run: func(command *cobra.Command, _ []string) { command.Println(hp.Schema()) },
		},
		&cobra.Command{
			Use: "init NAME", Short: "Print a starter scenario", Args: cobra.ExactArgs(1),
			RunE: func(command *cobra.Command, args []string) error {
				value, err := hp.Starter(args[0])
				if err == nil {
					command.Print(value)
				}

				return cliFailure("starter", err)
			},
		},
		&cobra.Command{
			Use:   "completion [bash|zsh|fish|powershell]",
			Short: "Generate shell completion (default bash)", Args: cobra.MaximumNArgs(1), RunE: completion,
		},
	)

	for _, spec := range []struct {
		use   string
		short string
	}{
		{auditCommand, "Check identities, timelines and relationships"},
		{"diagnostics", "Review deployment paths, response profile and defaults"},
		{"organization", "Show the resolved organization"},
		{"list", "List selected scenarios"},
		{"generators", "List available field generators"},
		{"validate [directory]", "Validate scenarios"},
		{"graph", "Print Mermaid resource graphs"},
		{"routes", "List reserved paths"},
		{previewCommand, "Render a sample record"},
		{simulateCommand, "Follow generated links in memory"},
		{benchmarkCommand, "Measure in-memory record generation"},
		{serveCommand, "Serve local previews on 127.0.0.1:9080"},
	} {
		root.AddCommand(scenarioCommand(spec.use, spec.short))
	}

	return root
}

func completion(command *cobra.Command, args []string) error {
	shell := "bash"
	if len(args) > 0 {
		shell = args[0]
	}

	out := command.OutOrStdout()

	switch shell {
	case "bash":
		return cliFailure("completion", command.Root().GenBashCompletionV2(out, true))
	case "zsh":
		return cliFailure("completion", command.Root().GenZshCompletion(out))
	case "fish":
		return cliFailure("completion", command.Root().GenFishCompletion(out, true))
	case "powershell":
		return cliFailure("completion", command.Root().GenPowerShellCompletionWithDesc(out))
	default:
		return cliError(fmt.Sprintf("unsupported shell %q", shell))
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
	settings := new(options)
	settings.steps = 100

	command := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, RunE: settings.execute}
	if command.Name() == "validate" {
		command.Args = cobra.MaximumNArgs(1)
	}

	settings.addCommonFlags(command)
	settings.addCommandFlags(command)

	return command
}

func (settings *options) addCommonFlags(command *cobra.Command) {
	flags := command.Flags()
	flags.StringVar(&settings.shape, "shape", "classic", "response profile: auto, classic, data or result")
	flags.StringVar(&settings.industry, "profile", "", "business profile")

	flags.StringVar(&settings.profile, "organization", "", "path to an organization YAML or JSON file")
	flags.StringVar(&settings.at, "at", "", "reference date in UTC (YYYY-MM-DD)")
	flags.StringVar(&settings.scenario, "scenario", "", "single scenario")
	flags.StringVar(&settings.continuation, "continuation", "v0/resources", "relative continuation path")
	flags.StringVar(&settings.preset, "preset", "all", "scenario preset")
	flags.StringVar(&settings.dir, "dir", "", "custom scenario directory")
	flags.Bool("all", true, "select all scenarios by default")

	if command.Name() != serveCommand {
		flags.BoolVar(&settings.machine, "json", false, "JSON output")
	}
}

func (settings *options) addCommandFlags(command *cobra.Command) {
	flags := command.Flags()
	if command.Name() == serveCommand {
		flags.BoolVar(&settings.observe, "observe", false,
			"emit local JSON events and alerts, and accept X-Demo-Client: alice or bob")
	}

	if command.Name() == simulateCommand {
		flags.BoolVar(&settings.adaptive, "adaptive", false, "enable per-client feedback")
		flags.BoolVar(&settings.catalog, "catalog", false, "create a temporary entry per scenario")
	}

	if command.Name() == auditCommand {
		flags.BoolVar(&settings.deep, "deep", false, "audit business relationships at five dates")
		flags.BoolVar(&settings.strict, "strict", false, "fail on warnings")
	}

	if slices.Contains([]string{
		"diagnostics", simulateCommand, benchmarkCommand, previewCommand,
		serveCommand, auditCommand, "organization",
	}, command.Name()) {
		flags.StringVar(&settings.seed, "seed", "",
			"reproducible preview or simulation seed (unavailable for serve)")
	}

	if slices.Contains([]string{simulateCommand, benchmarkCommand, previewCommand}, command.Name()) {
		flags.IntVar(&settings.steps, "steps", 100, "steps per entry")
	}
}

func (settings *options) execute(command *cobra.Command, args []string) error {
	cmd := command.Name()
	if cmd == "validate" && len(args) > 0 {
		settings.dir = args[0]
	}

	if settings.steps < 1 || settings.steps > maxSteps {
		return cliError("steps must be 1..1000000")
	}

	opts, err := settings.engineOptions(cmd)
	if err != nil {
		return err
	}

	if cmd == serveCommand {
		return serve(command.Context(), command.OutOrStdout(), opts, settings.observe)
	}

	engine, err := hp.New(opts...)
	if err != nil {
		return fmt.Errorf("configure engine: %w", err)
	}

	return settings.dispatch(command, opts, engine)
}

func (settings *options) dispatch(command *cobra.Command, opts []hp.Option, engine *hp.Engine) error {
	switch command.Name() {
	case auditCommand:
		return settings.audit(command, engine)
	case previewCommand, simulateCommand, benchmarkCommand:
		if settings.profile != "" {
			// Reuse the resolved profile even when its source can only be read once.
			opts[len(opts)-1] = hp.WithOrganization(engine.Organization())
		}

		return settings.walk(command, opts, engine)
	default:
		return settings.describe(command, engine)
	}
}

func (settings *options) engineOptions(cmd string) ([]hp.Option, error) {
	secret := make([]byte, 32)

	_, err := rand.Read(secret)
	if err != nil {
		return nil, fmt.Errorf("generate secret: %w", err)
	}

	opts := []hp.Option{
		hp.WithDefaultRoutes(), hp.WithResponseProfile(settings.shape),
		hp.WithSecret(string(secret)), hp.WithPreset(settings.preset),
		hp.WithOrganizationProfile(settings.industry), hp.WithAdaptiveBehavior(settings.adaptive),
		hp.WithContinuationPath(settings.continuation),
	}
	if cmd != serveCommand {
		opts = append(opts, hp.WithWarningHandler(nil))
	}

	if settings.at != "" {
		at, err := time.Parse(time.DateOnly, settings.at)
		if err != nil {
			return nil, fmt.Errorf("parse date: %w", err)
		}

		opts = append(opts, hp.WithReferenceTime(at))
	}

	if cmd == simulateCommand {
		opts = append(opts, hp.WithJourneyReuse(0))
	}

	return settings.withSources(cmd, opts)
}

func (settings *options) withSources(cmd string, opts []hp.Option) ([]hp.Option, error) {
	if cmd == auditCommand && settings.seed == "" {
		settings.seed = auditCommand
	}

	if settings.dir != "" {
		opts = append(opts, hp.WithScenarioFS(os.DirFS(settings.dir)))
	}

	if settings.scenario != "" {
		opts = append(opts, hp.WithScenarios(settings.scenario))
	}

	if settings.seed != "" {
		if cmd == serveCommand {
			return nil, cliError("server requires random journeys")
		}

		key := sha256.Sum256([]byte(settings.seed))
		opts = append(opts, hp.WithSecret(string(key[:])), hp.WithPreviewSeed(settings.seed))
	}

	if settings.profile != "" {
		opts = append(opts, hp.WithOrganizationFS(os.DirFS(filepath.Dir(settings.profile)),
			filepath.Base(settings.profile)))
	}

	return opts, nil
}

func (settings *options) show(command *cobra.Command, value any) error {
	if !settings.machine {
		command.Println(value)

		return nil
	}

	err := json.NewEncoder(command.OutOrStdout()).Encode(value)
	if err != nil {
		return fmt.Errorf("encode CLI output: %w", err)
	}

	return nil
}

func (settings *options) describe(command *cobra.Command, engine *hp.Engine) error {
	switch command.Name() {
	case "diagnostics":
		return settings.show(command, map[string]any{
			"routes": engine.Routes(),
			"shape":  engine.ResponseProfile(), "warnings": engine.Warnings(),
		})
	case "organization":
		return settings.show(command, engine.Organization())
	case "list", "validate":
		return settings.show(command, engine.Scenarios())
	case "generators":
		return settings.show(command, engine.Generators())
	case "routes":
		return settings.show(command, engine.Routes())
	case "graph":
		return settings.show(command, engine.Graph())
	}

	return nil
}

func (settings *options) audit(command *cobra.Command, engine *hp.Engine) error {
	audit := engine.Audit
	if settings.deep {
		audit = engine.DeepAudit
	}

	report := audit()
	for index := range report.Findings {
		report.Findings[index].Seed = settings.seed
	}

	if settings.machine {
		err := settings.show(command, report)
		if err != nil {
			return err
		}
	} else {
		for _, finding := range report.Findings {
			command.Printf("%s %s %s.%s.%s %s\n", finding.Severity, finding.Code, finding.Scenario,
				finding.Resource, finding.Field, finding.Message)
		}

		command.Printf("%d scenarios, %d/%d resources reachable, %d findings\n", report.Scenarios,
			report.Reachable, report.Resources, len(report.Findings))
	}

	return settings.checkAudit(report)
}

func (settings *options) checkAudit(report hp.AuditReport) error {
	for _, finding := range report.Findings {
		if settings.strict || finding.Severity == "error" {
			return errAudit
		}
	}

	return nil
}

// Use deployment routes for simulation unless the caller requests a catalog walk.
func (settings *options) walk(command *cobra.Command, opts []hp.Option, engine *hp.Engine) error {
	cmd := command.Name()
	names, opts := settings.walkRoutes(cmd, opts, engine)
	budget := hp.DefaultBudget()
	budget.Burst = len(names) * settings.steps

	if settings.adaptive {
		opts = append(opts, hp.WithClientLimit(budget.Burst, budget.Burst))
	}

	runner, err := hp.New(append(opts, hp.WithBudget(budget))...)
	if err != nil {
		return fmt.Errorf("configure engine: %w", err)
	}

	for _, name := range names {
		err := settings.walkEntry(command, runner, name)
		if err != nil {
			return err
		}
	}

	return nil
}

func (settings *options) walkRoutes(cmd string, opts []hp.Option, engine *hp.Engine) ([]string, []hp.Option) {
	names := engine.Scenarios()
	if cmd == simulateCommand && !settings.catalog {
		routes := engine.Routes()

		names = routes[:len(routes)-1]
		for index, path := range names {
			names[index] = strings.TrimPrefix(path, pathPrefix)
		}
	} else {
		bindings := make(map[string]string, len(names))
		for _, name := range names {
			bindings[name] = name
		}

		opts = append(opts, hp.WithRoutes(names...), hp.WithRouteScenarios(bindings))
	}

	return names, opts
}

func (settings *options) walkEntry(command *cobra.Command, runner *hp.Engine, name string) error {
	path := pathPrefix + name
	start := time.Now()
	total := 0

	for index := range settings.steps {
		resp, err := settings.walkStep(command, runner, name, path, index)
		if err != nil {
			return err
		}

		if command.Name() == previewCommand {
			command.Println(string(resp.Body))

			return nil
		}

		total += len(resp.Body)

		links, err := responseLinks(resp)
		if err != nil {
			return err
		}

		path = cmp.Or(nextLink(links, index), pathPrefix+name)
	}

	stats := map[string]any{
		"entry": pathPrefix + name, "steps": settings.steps, "bytes": total,
		"elapsed": time.Since(start).String(),
	}

	return settings.show(command, stats)
}

func (settings *options) walkStep(command *cobra.Command, runner *hp.Engine, name, path string,
	index int,
) (hp.Response, error) {
	const restartInterval = 20

	var meta hp.Metadata
	if settings.adaptive {
		meta.ClientID = previewCommand

		if index%restartInterval == 0 {
			path = pathPrefix + name
		}
	}

	resp, ok := runner.HandleWithMetadata(command.Context(), hp.Request{Method: "GET", Path: path}, meta)
	if !ok || resp.Status != 200 {
		return resp, cliError(fmt.Sprintf("%s step %d: status %d", name, index, resp.Status))
	}

	return resp, nil
}

func responseLinks(resp hp.Response) (map[string]string, error) {
	var record hp.Record

	err := json.Unmarshal(resp.Body, &record)
	if err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if resp.ContentType == "application/vnd.oai.openapi+json" {
		var doc struct {
			Paths map[string]struct {
				Get struct {
					OperationID string `json:"operationId"`
				} `json:"get"`
			} `json:"paths"`
		}

		err := json.Unmarshal(resp.Body, &doc)
		if err != nil {
			return nil, fmt.Errorf("decode response: %w", err)
		}

		record.Links = map[string]string{}
		for path, op := range doc.Paths {
			record.Links[op.Get.OperationID] = path
		}
	}

	return record.Links, nil
}

func nextLink(links map[string]string, step int) string {
	if step%3 == 2 && links["related"] != "" {
		return links["related"]
	}

	if step%2 == 1 || links["next"] == "" {
		return alternateLink(links)
	}

	return links["next"]
}

func alternateLink(links map[string]string) string {
	for _, key := range slices.Sorted(maps.Keys(links)) {
		if key != "next" {
			return links[key]
		}
	}

	return links["next"]
}

func cliFailure(op string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", op, err)
}

const benchmarkCommand = "benchmark"
