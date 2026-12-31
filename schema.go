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
		return "", fmt.Errorf("use a lowercase scenario name")
	}

	data, err := builtin.ReadFile("scenarios/warehouses.json")
	if err != nil {
		return "", err
	}

	return strings.Replace(string(data), `"name": "warehouses"`, `"name": "`+name+`"`, 1), nil
}
