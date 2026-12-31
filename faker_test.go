package utgard

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestFakerCatalog(t *testing.T) {
	t.Parallel()
	decoy := engine(t)

	names := decoy.Generators()
	require(t, slices.IsSorted(names), "unordered generators")

	for name := range fakerFields() {
		if !slices.Contains(names, name) || !strings.Contains(Schema(), `"`+name+`"`) {
			t.Fatalf("missing %s from catalog or schema", name)
		}

		generate := decoy.generators[name]
		for _, seed := range []uint64{0, 1, 42, ^uint64(0)} {
			value := generate(seed)
			require(t, value != "", name, seed)
			requireEqual(t, value, generate(seed))

			require(t, name != "faker.email" || strings.HasSuffix(value, "@example.invalid"), value)
		}
	}
}

func TestFakerScenario(t *testing.T) {
	t.Parallel()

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
	opts := append(make([]Option, 0, 5),
		WithStatelessLinks(true), WithScenarioFS(fs), WithScenarios("contacts"), WithPreviewSeed("demo"))
	decoy, replica := engine(t, opts...), engine(t, opts...)

	first := request(t, decoy, adminPath)
	if !strings.HasPrefix(mustAs[string](t, first.Fields["display"]), "Member ") {
		t.Fatal(first)
	}

	second := request(t, decoy, first.Links[nextEdge])
	if first.Fields["mail"] == second.Fields["mail"] {
		t.Fatal("page did not change")
	}

	if !reflect.DeepEqual(second.Fields, request(t, replica, first.Links[nextEdge]).Fields) {
		t.Fatal("replica produced different fields")
	}

	custom := engine(t, append(opts, WithGenerator("faker.name", func(uint64) string { return "Casey" }))...)
	if request(t, custom, adminPath).Fields["display"] != "Member Casey" {
		t.Fatal("custom generator was ignored")
	}
}
