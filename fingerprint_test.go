package utgard_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/builtin"
)

// Text that two deployments share would identify Utgard. Responses may share only the strings of the profile and the
// names of the fields.
func TestDeploymentsShareNoText(t *testing.T) {
	t.Parallel()

	const secrets = 100

	owner := map[string]int{}

	for number := range secrets {
		for text := range responseTexts(t, fmt.Sprintf("%032d", number)) {
			first, seen := owner[text]
			if seen {
				t.Errorf("secrets %d and %d both return %q", first, number, text)
			}

			owner[text] = number
		}
	}

	if len(owner) < 100*secrets {
		t.Errorf("only %d strings were compared", len(owner))
	}
}

// responseTexts returns every string in the first lists and their records of one deployment.
func responseTexts(t *testing.T, secret string) map[string]bool {
	t.Helper()

	decoys := make([]utgard.Decoy, 0, len(builtin.Kinds()))
	for index, kind := range builtin.Kinds() {
		decoys = append(decoys, utgard.Decoy{Path: "/" + kind, Kind: kind, ID: uint16(index + 1), Issues: true})
	}

	engine, err := utgard.New(utgard.Config{Secret: []byte(secret), Decoys: decoys})
	if err != nil {
		t.Fatal(err)
	}

	handler := engine.Middleware(http.NotFoundHandler())
	texts := map[string]bool{}

	for _, decoy := range decoys {
		list := getJSON(t, handler, decoy.Path)
		collect(list, texts)

		for _, id := range idsOf(t, list) {
			collect(getJSON(t, handler, decoy.Path+"/"+id), texts)
		}
	}

	return texts
}

func idsOf(t *testing.T, list map[string]any) []string {
	t.Helper()

	rows, ok := list["data"].([]any)
	if !ok || len(rows) == 0 {
		t.Fatalf("list without records: %v", list)
	}

	ids := make([]string, 0, len(rows))

	for _, row := range rows {
		fields, _ := row.(map[string]any) //nolint:errcheck // Another type has no id, and the request below fails.
		ids = append(ids, fmt.Sprint(fields["id"]))
	}

	return ids
}

func getJSON(t *testing.T, handler http.Handler, path string) map[string]any {
	t.Helper()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

	// Records with a key add Cache-Control. TestCachesDoNotStoreKeysAndRefusals checks where it appears.
	names := strings.Join(slices.Sorted(maps.Keys(recorder.Header())), " ")
	if strings.TrimPrefix(names, "Cache-Control ") != "Content-Length Content-Type" {
		t.Errorf("GET %s has the headers %v", path, names)
	}

	var body map[string]any

	err := json.Unmarshal(recorder.Body.Bytes(), &body)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}

	return body
}

// collect adds the strings below value. Field names are not values, so it skips them.
func collect(value any, texts map[string]bool) {
	switch typed := value.(type) {
	case string:
		texts[typed] = true
	case []any:
		for _, item := range typed {
			collect(item, texts)
		}
	case map[string]any:
		for _, item := range typed {
			collect(item, texts)
		}
	}
}
