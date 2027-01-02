package orgsim

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	maxScenarioBytes = 256 * 1024
	maxResources     = 128
	maxFields        = 64
	maxChoices       = 128
	maxTextLength    = 128
	maxGroupSize     = 1000

	typeJSON   = "json"
	typeNumber = "number"
)

//go:embed scenarios
var scenarios embed.FS

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)

var (
	errSize      = errors.New("document is too large")
	errDocuments = errors.New("expected a single document")
	errHeader    = errors.New("expected apiVersion utgard/v1, kind Scenario, a lowercase name and up to 128 resources")
	errResource  = errors.New("invalid resource name, entity or number of fields")
	errField     = errors.New("invalid field name, entity, prefix or values")
	errGenerator = errors.New("unknown generator")
	errType      = errors.New("the type does not fit the generator")
	errChoice    = errors.New("json values must be scalars or lists")
	errDated     = errors.New("dated names must be values of status, and need created_at with the timestamp generator")
	errGroup     = errors.New("invalid group")
	errConflict  = errors.New("two resources describe the same entity differently")
)

type (
	scenario struct {
		APIVersion string `yaml:"apiVersion"`
		Kind       string `yaml:"kind"`
		Metadata   struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		} `yaml:"metadata"`
		Spec struct {
			Resources map[string]resource `yaml:"resources"`
		} `yaml:"spec"`
	}

	resource struct {
		// Entity is the record kind. Default is the scenario and resource name. Resources with one entity are merged.
		Entity string           `yaml:"entity"`
		Fields map[string]field `yaml:"fields"`
		// Dated lists the values of status that add a time, such as closed for closed_at.
		Dated []string `yaml:"dated"`
		// Groups maps a parent entity to the number of these records that it has.
		Groups map[string]uint64 `yaml:"groups"`
	}

	field struct {
		Generator string `yaml:"generator"`
		// Entity is the record that the value describes. Default is the record itself.
		Entity string   `yaml:"entity"`
		Type   string   `yaml:"type"`
		Prefix string   `yaml:"prefix"`
		Values []string `yaml:"values"`
	}

	// kind is a validated resource.
	kind struct {
		fields map[string]column
		dated  []string
		groups map[string]uint64
	}

	column struct {
		field

		choices []any
	}
)

// decode reads one document and rejects unknown keys.
func decode(reader io.Reader, limit int64, target any) error {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	if int64(len(data)) > limit {
		return errSize
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	err = decoder.Decode(target)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}

	if !errors.Is(decoder.Decode(new(any)), io.EOF) {
		return errDocuments
	}

	return nil
}

func loadScenario(reader io.Reader) (scenario, error) {
	var loaded scenario

	err := decode(reader, maxScenarioBytes, &loaded)
	if err != nil {
		return scenario{}, err
	}

	if loaded.Kind != "Scenario" || loaded.APIVersion != "utgard/v1" ||
		!namePattern.MatchString(loaded.Metadata.Name) || len(loaded.Spec.Resources) > maxResources {
		return scenario{}, errHeader
	}

	return loaded, nil
}

// prepareKinds compiles the built-in scenarios and then the custom ones.
func (s *Source) prepareKinds(custom fs.FS) error {
	s.kinds = map[string]kind{}

	err := s.loadAll(scenarios)
	if err != nil {
		return err
	}

	if custom != nil {
		err = s.loadAll(custom)
		if err != nil {
			return err
		}
	}

	return s.prepareCounts()
}

func (s *Source) loadAll(files fs.FS) error {
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !slices.Contains([]string{".json", ".yaml", ".yml"}, path.Ext(name)) {
			return err
		}

		err = s.loadFile(files, name)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("load: %w", err)
	}

	return nil
}

func (s *Source) loadFile(files fs.FS, name string) error {
	file, err := files.Open(name)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	loaded, err := loadScenario(file)

	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}

	for key, item := range loaded.Spec.Resources {
		err = s.addResource(loaded.Metadata.Name+"_"+key, item)
		if err != nil {
			return fmt.Errorf("resource %s: %w", key, err)
		}
	}

	return nil
}

func (s *Source) addResource(fallback string, item resource) error {
	entity := item.Entity
	if entity == "" {
		entity = fallback
	}

	if !namePattern.MatchString(entity) || len(item.Fields) > maxFields {
		return fmt.Errorf("%q: %w", entity, errResource)
	}

	compiled, err := item.compile(entity)
	if err != nil {
		return err
	}

	existing, found := s.kinds[entity]
	if found {
		return existing.merge(compiled)
	}

	s.kinds[entity] = compiled

	return nil
}

func (r resource) compile(entity string) (kind, error) {
	compiled := kind{fields: make(map[string]column, len(r.Fields)), dated: r.Dated, groups: r.Groups}

	for name, item := range r.Fields {
		if item.Entity == "" {
			item.Entity = entity
		}

		choices, err := item.compile(name)
		if err != nil {
			return kind{}, fmt.Errorf("field %s: %w", name, err)
		}

		compiled.fields[name] = column{field: item, choices: choices}
	}

	return compiled, errors.Join(r.validateDated(), r.validateGroups(entity))
}

func (r resource) validateDated() error {
	for _, status := range r.Dated {
		if !namePattern.MatchString(status) || !slices.Contains(r.Fields["status"].Values, status) ||
			r.Fields["created_at"].Generator != generatorTimestamp {
			return fmt.Errorf("%q: %w", status, errDated)
		}
	}

	return nil
}

func (r resource) validateGroups(entity string) error {
	for parent, size := range r.Groups {
		if parent == entity || !namePattern.MatchString(parent) || size == 0 || size > maxGroupSize {
			return fmt.Errorf("%q: %w", parent, errGroup)
		}
	}

	return nil
}

// compile validates a field and returns the values of an enum. Core adds the id field itself.
func (f field) compile(name string) ([]any, error) {
	if name == "id" || !namePattern.MatchString(name) || !namePattern.MatchString(f.Entity) ||
		len(f.Prefix) > maxTextLength {
		return nil, errField
	}

	if !slices.Contains(generators(), f.Generator) {
		return nil, fmt.Errorf("%q: %w", f.Generator, errGenerator)
	}

	if !f.validType() {
		return nil, errType
	}

	return f.compileChoices()
}

// validType also rejects a prefix on a value that is not text.
func (f field) validType() bool {
	if f.Prefix != "" && (f.Type == typeJSON || !f.textual()) {
		return false
	}

	switch f.Type {
	case "", "string":
		return !strings.HasPrefix(f.Generator, "invoice.")
	case typeNumber:
		return strings.HasPrefix(f.Generator, "invoice.")
	default:
		return f.Type == typeJSON && f.Generator == generatorEnum
	}
}

func (f field) textual() bool {
	return !slices.Contains([]string{
		generatorUUID, generatorManager, generatorTimestamp, generatorTotal, generatorQuantity, generatorPrice,
	}, f.Generator)
}

func (f field) compileChoices() ([]any, error) {
	if f.Generator != generatorEnum {
		return nil, nil
	}

	if len(f.Values) == 0 || len(f.Values) > maxChoices {
		return nil, errField
	}

	choices := make([]any, len(f.Values))

	for position, text := range f.Values {
		choice, err := f.compileChoice(text)
		if err != nil {
			return nil, err
		}

		choices[position] = choice
	}

	return choices, nil
}

func (f field) compileChoice(text string) (any, error) {
	if len(text) > maxTextLength {
		return nil, errField
	}

	if f.Type != typeJSON {
		return text, nil
	}

	var choice any

	err := json.Unmarshal([]byte(text), &choice)
	if err != nil || !plain(choice) {
		return nil, fmt.Errorf("%q: %w", text, errChoice)
	}

	return choice, nil
}

// plain reports whether core can render a decoded JSON value.
func plain(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		return false
	case []any:
		return !slices.ContainsFunc(typed, func(item any) bool { return !plain(item) })
	default:
		return true
	}
}

// merge adds the fields of another view of the same entity. Shared parts must be equal.
func (k kind) merge(other kind) error {
	if !slices.Equal(k.dated, other.dated) || !reflect.DeepEqual(k.groups, other.groups) {
		return errConflict
	}

	for name, item := range other.fields {
		existing, found := k.fields[name]
		if found && !reflect.DeepEqual(existing, item) {
			return fmt.Errorf("field %s: %w", name, errConflict)
		}

		k.fields[name] = item
	}

	return nil
}
