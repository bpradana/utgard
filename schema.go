package utgard

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed schema/scenario.schema.json
var schema string

// Schema returns the embedded JSON Schema for editor integration.
func Schema() string { return schema }

// Starter returns a synthetic scenario template without writing to disk.
func Starter(name string) (string, error) {
	if !nameRE.MatchString(name) {
		return "", configError("use a lowercase scenario name")
	}

	data, err := builtin.ReadFile("scenarios/warehouses.json")
	if err != nil {
		return "", fmt.Errorf("read starter: %w", err)
	}

	return strings.Replace(string(data), `"name": "warehouses"`, `"name": "`+name+`"`, 1), nil
}
