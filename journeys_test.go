package utgard

import (
	"os"
	"reflect"
	"testing"
)

func TestMessagingJourney(t *testing.T) {
	e := engine(t, WithScenarios("messaging"))
	first := request(t, e, "/api/admin")
	second := request(t, e, first.Links["next"])

	if second.Scenario != "messaging" || second.Resource != "conversations" || second.Page != 1 {
		t.Fatalf("unexpected destination: %s/%s page %d", second.Scenario, second.Resource, second.Page)
	}

	refreshed := request(t, e, first.Links["next"])
	if !reflect.DeepEqual(second.Fields, refreshed.Fields) {
		t.Fatal("refresh changed the conversation")
	}

	messages := request(t, e, second.Links["messages"])
	if messages.Resource != "messages" {
		t.Fatalf("messages opened %s", messages.Resource)
	}
}

func TestMuseumJourney(t *testing.T) {
	e := engine(t, WithScenarioFS(os.DirFS("examples/museum")), WithScenarios("museum"))

	visit := func(path, resource string, page uint64) Record {
		t.Helper()

		record := request(t, e, path)
		if record.Scenario != "museum" || record.Resource != resource || record.Page != page || len(record.Fields) == 0 {
			t.Fatalf("expected %s page %d with fields, got %s/%s page %d", resource, page, record.Scenario, record.Resource, record.Page)
		}

		return record
	}

	first := visit("/api/admin", "collections", 0)
	second := visit(first.Links["next"], "collections", 1)
	object := visit(second.Links["browse"], "objects", 1)
	report := visit(object.Links["history"], "inspections", 1)
	again := visit(report.Links["item"], "objects", 1)
	parent := visit(object.Links["collection"], "collections", 1)
	venue := visit(second.Links["directory"], "venues", 0)
	catalog := visit(venue.Links["catalog"], "collections", 0)

	if !reflect.DeepEqual(object.Fields, again.Fields) || !reflect.DeepEqual(second.Fields, parent.Fields) || !reflect.DeepEqual(first.Fields, catalog.Fields) {
		t.Fatal("revisiting a museum record changed its fields")
	}
}

func TestCommerceJourney(t *testing.T) {
	e := engine(t, WithPreset("commerce"))
	next := map[string]string{"marketplace": "inventory", "inventory": "fulfillment", "fulfillment": "billing", "billing": "marketplace"}
	first := request(t, e, "/api/admin")
	current := first

	for range len(next) {
		related := request(t, e, current.Links["related"])
		if related.Scenario != next[current.Scenario] || related.Page != 0 {
			t.Fatalf("from %s reached %s page %d", current.Scenario, related.Scenario, related.Page)
		}

		current = related
	}

	if current.Scenario != first.Scenario || !reflect.DeepEqual(current.Fields, first.Fields) {
		t.Fatal("four related links should return to the first record")
	}
}
