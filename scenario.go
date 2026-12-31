// Package utgard serves bounded, synthetic HTTP resource graphs.
package utgard

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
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
	Type      string   `json:"Type"`
	Entity    string   `json:"Entity"`
	Generator string   `json:"Generator"`
	Prefix    string   `json:"Prefix"`
	Values    []string `json:"Values"`
}

type (
	// Relation links to a resource in the same scenario with cardinality one or many.
	Relation struct {
		Resource    string `json:"Resource"`
		Cardinality string `json:"Cardinality"`
	}

	// Resource defines the fields and outgoing links of one node type.
	Resource struct {
		Groups    map[string]uint64   `json:"Groups"`
		Dated     []string            `json:"Dated"`
		Entity    string              `json:"Entity"`
		Related   []string            `json:"Related"`
		Fields    map[string]Field    `json:"Fields"`
		Relations map[string]Relation `json:"Relations"`
	}
)

// Scenario describes a versioned entry resource and its graph.
type Scenario struct {
	APIVersion string `json:"APIVersion" yaml:"apiVersion"`
	Kind       string `json:"Kind"`
	Metadata   struct {
		Name        string
		Description string
	} `json:"Metadata"`
	Spec struct {
		Entry     string
		Resources map[string]Resource
	} `json:"Spec"`
}

// Keep the serialized revision stable without changing the public anonymous field types.
type scenarioRevision struct {
	APIVersion string `json:"APIVersion"`
	Kind       string `json:"Kind"`
	Metadata   struct {
		Name        string `json:"Name"`
		Description string `json:"Description"`
	} `json:"Metadata"`
	Spec struct {
		Entry     string              `json:"Entry"`
		Resources map[string]Resource `json:"Resources"`
	} `json:"Spec"`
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
	var scenario Scenario

	data, err := io.ReadAll(io.LimitReader(reader, 262145))
	if err != nil {
		return scenario, fmt.Errorf("decode scenario: %w", err)
	}

	const maxScenarioBytes = 262144
	if len(data) > maxScenarioBytes {
		return scenario, configError("scenario exceeds 256 KiB")
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	err = decoder.Decode(&scenario)
	if err != nil {
		return scenario, fmt.Errorf("decode scenario: %w", err)
	}

	if !errors.Is(decoder.Decode(new(any)), io.EOF) {
		return scenario, configError("expected a single document")
	}

	return scenario, nil
}

func (e *Engine) load(files fs.FS) error {
	err := fs.WalkDir(files, ".", func(filename string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() || !slices.Contains([]string{".json", ".yaml", ".yml"}, path.Ext(filename)) {
			return nil
		}

		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s: %w", filename, configError("expected regular file"))
		}

		return e.loadFile(files, filename)
	})
	if err != nil {
		return fmt.Errorf("load catalog: %w", err)
	}

	return nil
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
			lines = append(lines, e.resourceEdges(n, k, r)...)
		}
	}

	slices.Sort(lines)

	return "graph LR\n" + strings.Join(lines, "\n")
}

func (e *Engine) loadFile(files fs.FS, filename string) error {
	file, err := files.Open(filename)
	if err != nil {
		return fmt.Errorf("open scenario: %w", err)
	}

	scenario, parseErr := LoadScenario(file)
	closeErr := file.Close()

	if parseErr != nil {
		return fmt.Errorf("%s: %w", filename, parseErr)
	}

	if closeErr != nil {
		return fmt.Errorf("%s: %w", filename, closeErr)
	}

	err = e.validateScenario(filename, scenario)
	if err != nil {
		return err
	}

	data, err := json.Marshal(scenarioRevision(scenario))
	if err != nil {
		return fmt.Errorf("serialize scenario: %w", err)
	}

	sum := sha256.Sum256(data)
	e.catalog[scenario.Metadata.Name] = pack{scenario, hex.EncodeToString(sum[:6])}

	return nil
}

func (e *Engine) validateScenario(filename string, scenario Scenario) error {
	name := scenario.Metadata.Name
	if !validScenarioHeader(scenario) || len(scenario.Spec.Resources) > 128 || len(e.catalog) >= 256 {
		return fmt.Errorf("%s: %w", filename, configError("invalid metadata or resource limit"))
	}

	if _, ok := e.catalog[name]; ok {
		return fmt.Errorf("%s: %w %s", filename, configError("duplicate scenario"), name)
	}

	if _, ok := scenario.Spec.Resources[scenario.Spec.Entry]; !ok {
		return fmt.Errorf("%s: %w", filename, configError("unknown entry"))
	}

	for name, resource := range scenario.Spec.Resources {
		err := e.validateResource(filename, name, resource, scenario)
		if err != nil {
			return err
		}
	}

	return nil
}

func validScenarioHeader(s Scenario) bool {
	return s.Kind == "Scenario" && s.APIVersion == "utgard/v1" && nameRE.MatchString(s.Metadata.Name)
}

func (e *Engine) validateResource(filename, resourceName string, resource Resource, scenario Scenario) error {
	if !nameRE.MatchString(resourceName) || len(resource.Fields) > 64 || len(resource.Relations) > 3 {
		return fmt.Errorf("%s: %w %s", filename, configError("invalid resource"), resourceName)
	}

	for key, v := range resource.Fields {
		err := e.validateField(filename, resourceName, key, v)
		if err != nil {
			return err
		}
	}

	for key, v := range resource.Relations {
		if !validRelation(scenario, key, v) {
			return fmt.Errorf("%s: %w %s.%s", filename, configError("invalid relation"), resourceName, key)
		}
	}

	return nil
}

func validRelation(s Scenario, key string, v Relation) bool {
	_, exists := s.Spec.Resources[v.Resource]
	reserved := []string{"previous_day", "recent", "next", "related"}

	return exists && nameRE.MatchString(key) && !slices.Contains(reserved, key) &&
		(v.Cardinality == "one" || v.Cardinality == "many")
}

func (e *Engine) validateField(filename, k, key string, field Field) error {
	if !nameRE.MatchString(key) || len(field.Prefix) > 64 || len(field.Values) > 128 || !e.knownFieldGenerator(field) {
		return fmt.Errorf("%s: %w %s.%s (%s)", filename, configError("invalid field"), k, key, field.Generator)
	}

	err := validateFieldType(key, field)
	if err != nil {
		return err
	}

	return validateChoices(filename, key, field)
}

func (e *Engine) knownFieldGenerator(v Field) bool {
	if v.Generator == "enum" {
		return len(v.Values) > 0
	}

	return e.generators[v.Generator] != nil || slices.Contains(worldGenerators(), v.Generator)
}

func validateFieldType(key string, field Field) error {
	switch field.Type {
	case "", "string":
	case "number":
		if !validNumberField(field) {
			return fmt.Errorf("%s: %w", key, configError("number requires an invoice generator"))
		}
	case "json":
		if field.Generator != "enum" || field.Prefix != "" {
			return fmt.Errorf("%s: %w", key, configError("json requires literal choices"))
		}
	default:
		return fmt.Errorf("%s: %w", key, configError("unknown field type"))
	}

	return nil
}

func validateChoices(filename, key string, v Field) error {
	for _, value := range v.Values {
		if v.Type == "json" && json.Unmarshal([]byte(value), new(any)) != nil {
			return fmt.Errorf("%s: %w", key, configError("invalid JSON choice"))
		}

		const maxChoiceBytes = 128
		if len(value) > maxChoiceBytes {
			return fmt.Errorf("%s: %w", filename, configError("oversized enum"))
		}
	}

	return nil
}

func validNumberField(v Field) bool {
	return strings.HasPrefix(v.Generator, "invoice.") && v.Prefix == ""
}

func (e *Engine) resourceEdges(name, resourceName string, resource Resource) []string {
	var lines []string

	for _, target := range resource.Related {
		if e.enabled[strings.Split(target, ".")[0]] {
			lines = append(lines, name+"_"+resourceName+" -->|related| "+strings.ReplaceAll(target, ".", "_"))
		}
	}

	for label, v := range resource.Relations {
		lines = append(lines, name+"_"+resourceName+" -->|"+label+"| "+name+"_"+v.Resource)
	}

	return lines
}
