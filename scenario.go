// Package utgard serves bounded, synthetic HTTP resource graphs.
package utgard

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed scenarios
var builtin embed.FS
var nameRE = regexp.MustCompile("^[a-z][a-z0-9_-]{0,39}$")

// Field selects a generator, optional prefix and enum choices.
type Field struct {
	Type      string
	Entity    string
	Generator string
	Prefix    string
	Values    []string
}

type (
	// Relation links to a resource in the same scenario with cardinality one or many.
	Relation struct {
		Resource    string
		Cardinality string
	}

	// Resource defines the fields and outgoing links of one node type.
	Resource struct {
		Groups    map[string]uint64
		Dated     []string
		Entity    string
		Related   []string
		Fields    map[string]Field
		Relations map[string]Relation
	}
)

// Scenario describes a versioned entry resource and its graph.
type Scenario struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string
	Metadata   struct {
		Name        string
		Description string
	}
	Spec struct {
		Entry     string
		Resources map[string]Resource
	}
}

type (
	// Generator turns a field seed into a stable, bounded string. It must be concurrency safe.
	Generator func(seed uint64) string

	pack struct {
		Scenario
		revision string
	}
)

// LoadScenario decodes one JSON or YAML document up to 256 KiB. New validates relationships.
func LoadScenario(reader io.Reader) (Scenario, error) {
	var s Scenario

	b, err := io.ReadAll(io.LimitReader(reader, 262145))
	if err != nil {
		return s, err
	}

	if len(b) > 262144 {
		return s, fmt.Errorf("scenario exceeds 256 KiB")
	}

	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)

	if err = d.Decode(&s); err != nil {
		return s, err
	}

	if !errors.Is(d.Decode(new(any)), io.EOF) {
		return s, fmt.Errorf("expected a single document")
	}

	return s, nil
}

func (e *Engine) load(f fs.FS) error {
	return fs.WalkDir(f, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !slices.Contains([]string{".json", ".yaml", ".yml"}, path.Ext(p)) {
			return nil
		}

		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: expected regular file", p)
		}

		file, err := f.Open(p)
		if err != nil {
			return err
		}

		defer func() { _ = file.Close() }()

		s, err := LoadScenario(file)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}

		n := s.Metadata.Name
		if s.Kind != "Scenario" || s.APIVersion != "utgard/v1" || !nameRE.MatchString(n) || len(s.Spec.Resources) > 128 || len(e.catalog) >= 256 {
			return fmt.Errorf("%s: invalid metadata or resource limit", p)
		}

		if _, ok := e.catalog[n]; ok {
			return fmt.Errorf("%s: duplicate scenario %s", p, n)
		}

		if _, ok := s.Spec.Resources[s.Spec.Entry]; !ok {
			return fmt.Errorf("%s: unknown entry", p)
		}

		for k, r := range s.Spec.Resources {
			if !nameRE.MatchString(k) || len(r.Fields) > 64 || len(r.Relations) > 3 {
				return fmt.Errorf("%s: invalid resource %s", p, k)
			}

			for key, v := range r.Fields {
				if !nameRE.MatchString(key) || len(v.Prefix) > 64 || len(v.Values) > 128 || v.Generator == "enum" && len(v.Values) == 0 || e.generators[v.Generator] == nil && v.Generator != "enum" && !slices.Contains(worldGenerators, v.Generator) {
					return fmt.Errorf("%s: invalid field %s.%s (%s)", p, k, key, v.Generator)
				}

				switch v.Type {
				case "", "string":
				case "number":
					if !strings.HasPrefix(v.Generator, "invoice.") || v.Prefix != "" {
						return fmt.Errorf("%s: number requires an invoice generator", key)
					}
				case "json":
					if v.Generator != "enum" || v.Prefix != "" {
						return fmt.Errorf("%s: json requires literal choices", key)
					}
				default:
					return fmt.Errorf("%s: unknown field type", key)
				}

				for _, value := range v.Values {
					if v.Type == "json" && json.Unmarshal([]byte(value), new(any)) != nil {
						return fmt.Errorf("%s: invalid JSON choice", key)
					}

					if len(value) > 128 {
						return fmt.Errorf("%s: oversized enum", p)
					}
				}
			}

			for key, v := range r.Relations {
				if _, ok := s.Spec.Resources[v.Resource]; key == "previous_day" || key == "recent" || key == "next" || key == "related" || !ok || !nameRE.MatchString(key) || v.Cardinality != "one" && v.Cardinality != "many" {
					return fmt.Errorf("%s: invalid relation %s.%s", p, k, key)
				}
			}
		}

		data, _ := json.Marshal(s)
		sum := sha256.Sum256(data)
		e.catalog[n] = pack{s, fmt.Sprintf("%x", sum[:6])}

		return nil
	})
}

// Scenarios returns a copy of the enabled names in selection order.
func (e *Engine) Scenarios() []string { return slices.Clone(e.names) }

// Graph returns Mermaid source for the declared relationships of a scenario.
func (e *Engine) Graph(names ...string) string {
	if len(names) == 0 {
		names = e.names
	}

	var lines []string

	for _, n := range names {
		for k, r := range e.catalog[n].Spec.Resources {
			for _, target := range r.Related {
				if e.enabled[strings.Split(target, ".")[0]] {
					lines = append(lines, n+"_"+k+" -->|related| "+strings.ReplaceAll(target, ".", "_"))
				}
			}

			for label, v := range r.Relations {
				lines = append(lines, n+"_"+k+" -->|"+label+"| "+n+"_"+v.Resource)
			}
		}
	}

	slices.Sort(lines)

	return "graph LR\n" + strings.Join(lines, "\n")
}
