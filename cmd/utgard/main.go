// Command utgard previews scenarios without application infrastructure.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"time"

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
	cmds := "version init list generators validate graph routes simulate benchmark preview schema serve completion"

	if len(args) == 1 {
		switch args[0] {
		case "version", "--version":
			version := releaseVersion
			if info, ok := debug.ReadBuildInfo(); version == "" && ok {
				version = info.Main.Version
			}

			if version == "" {
				version = "(devel)"
			}

			fmt.Println("utgard", version)

			return nil
		case "help", "--help", "-h":
			fmt.Printf("usage: utgard [%s]\n", cmds)
			return nil
		}
	}

	if len(args) == 0 || !slices.Contains(strings.Fields(cmds), args[0]) {
		return fmt.Errorf("usage: utgard [%s]", cmds)
	}

	cmd := args[0]
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	n := f.String("scenario", "", "single scenario")
	preset := f.String("preset", "all", "preset")
	dir := f.String("dir", "", "custom directory")
	steps := f.Int("steps", 100, "steps per scenario")
	seed := f.String("seed", "", "reproducible preview or simulation seed")
	machine := f.Bool("json", false, "JSON output")
	f.Bool("all", true, "all scenarios by default")

	if err := f.Parse(args[1:]); err != nil {
		return err
	}

	if cmd == "completion" {
		fmt.Println("complete -W '" + cmds + "' utgard")
		return nil
	}

	if cmd == "schema" {
		fmt.Println(hp.Schema())
		return nil
	}

	if cmd == "init" {
		return hp.Init(f.Arg(0))
	}

	if cmd == "validate" && f.Arg(0) != "" {
		*dir = f.Arg(0)
	}

	if *steps < 1 || *steps > 1000000 {
		return fmt.Errorf("steps must be 1..1000000")
	}

	secret := make([]byte, 32)
	rand.Read(secret)

	opts := []hp.Option{hp.WithSecret(string(secret)), hp.WithPreset(*preset)}
	if *dir != "" {
		opts = append(opts, hp.WithScenarioFS(os.DirFS(*dir)))
	}

	if *n != "" {
		opts = append(opts, hp.WithScenarios(*n))
	}

	if *seed != "" {
		if cmd == "serve" {
			return fmt.Errorf("server requires random journeys")
		}

		key := sha256.Sum256([]byte(*seed))
		opts = append(opts, hp.WithSecret(string(key[:])), hp.WithPreviewSeed(*seed))
	}

	e, err := hp.New(opts...)
	if err != nil {
		return err
	}

	show := func(v any) {
		if *machine {
			_ = json.NewEncoder(os.Stdout).Encode(v)
		} else {
			fmt.Println(v)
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

			for i := 0; i < *steps; i++ {
				o, ok := a.Handle(context.Background(), hp.Request{Method: "GET", Path: p})
				if !ok || o.Status != 200 {
					return fmt.Errorf("%s step %d: status %d", name, i, o.Status)
				}

				if cmd == "preview" {
					fmt.Println(string(o.Body))
					break
				}

				total += len(o.Body)

				var r hp.Record
				if err := json.Unmarshal(o.Body, &r); err != nil {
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
				show(map[string]any{"scenario": name, "steps": *steps, "bytes": total, "elapsed": time.Since(start).String()})
			}
		}
	}

	return nil
}
