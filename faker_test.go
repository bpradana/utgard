package utgard

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestFakerCatalog(t *testing.T) {
	a := engine(t)

	names := a.Generators()
	if !slices.IsSorted(names) {
		t.Fatal("unordered generators")
	}

	for name := range fakerFields {
		if !slices.Contains(names, name) || !strings.Contains(Schema(), `"`+name+`"`) {
			t.Fatalf("missing %s from catalog or schema", name)
		}

		generate := a.generators[name]
		for _, seed := range []uint64{0, 1, 42, ^uint64(0)} {
			value := generate(seed)
			if value == "" || value != generate(seed) {
				t.Fatalf("%s unstable or empty for seed %d: %q", name, seed, value)
			}

			if name == "faker.email" && !strings.HasSuffix(value, "@example.invalid") {
				t.Fatal(value)
			}
		}
	}
}

func TestFakerScenario(t *testing.T) {
	fs := fstest.MapFS{"contacts.yaml": {Data: []byte(`
apiVersion: utgard/v1
kind: Scenario
metadata: {name: contacts}
spec:
  entry: members
  resources:
    members:
      fields:
        display: {generator: faker.name, prefix: "Member "}
        mail: {generator: faker.email}
`)}}
	opts := []Option{WithStatelessLinks(true), WithScenarioFS(fs), WithScenarios("contacts"), WithPreviewSeed("demo")}
	a, b := engine(t, opts...), engine(t, opts...)

	first := request(t, a, "/api/admin")
	if !strings.HasPrefix(first.Fields["display"].(string), "Member ") {
		t.Fatal(first)
	}

	second := request(t, a, first.Links["next"])
	if first.Fields["mail"] == second.Fields["mail"] {
		t.Fatal("page did not change")
	}

	if !reflect.DeepEqual(second.Fields, request(t, b, first.Links["next"]).Fields) {
		t.Fatal("replica produced different fields")
	}

	custom := engine(t, append(opts, WithGenerator("faker.name", func(uint64) string { return "Casey" }))...)
	if request(t, custom, "/api/admin").Fields["display"] != "Member Casey" {
		t.Fatal("custom generator was ignored")
	}
}
