package utgard

import (
	_ "embed"
	"fmt"
	"os"
	"strings"
)

//go:embed schema/scenario.schema.json
var schema string

// Schema returns the embedded JSON Schema for editor integration.
func Schema() string { return schema }

// Init creates a starter JSON file in the current directory without replacing existing files.
func Init(name string) error {
	if !nameRE.MatchString(name) {
		return fmt.Errorf("use a lowercase scenario name")
	}

	data, _ := builtin.ReadFile("scenarios/warehouses.json")

	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}

	defer func() { _ = root.Close() }()

	file, err := root.OpenFile(name+".json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	_, err = file.WriteString(strings.Replace(string(data), `"name": "warehouses"`, `"name": "`+name+`"`, 1))
	if err != nil {
		_ = file.Close()
		return err
	}

	return file.Close()
}
