package utgard_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	fencePattern   = regexp.MustCompile("(?ms)^```([a-z]*)\n(.*?)^```$")
	linkPattern    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	headingPattern = regexp.MustCompile(`(?m)^#+ (.+)$`)
	versionPattern = regexp.MustCompile(`github\.com/bpradana/utgard([a-z0-9/]*)@(v[^\s` + "`" + `]+)`)
	installPattern = regexp.MustCompile(`(?m)^go (get|install) github\.com/bpradana/utgard\S*`)
)

// pages returns every Markdown file by path. The checks need the whole repository, which a copy of only the core lacks.
func pages(t *testing.T) map[string]string {
	t.Helper()

	_, err := os.Stat("adapters")
	if err != nil {
		t.Skip("the other modules are not here")
	}

	found := map[string]string{}

	err = filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}

		content, err := os.ReadFile(path) //nolint:gosec // A file of this repository.
		found[path] = string(content)

		return err //nolint:wrapcheck // The test prints it.
	})
	if err != nil {
		t.Fatal(err)
	}

	return found
}

func TestDocumentationLinks(t *testing.T) {
	t.Parallel()

	documents := pages(t)

	for path, content := range documents {
		for _, match := range linkPattern.FindAllStringSubmatch(fencePattern.ReplaceAllString(content, ""), -1) {
			if !strings.Contains(match[1], "://") && !resolves(documents, path, match[1]) {
				t.Errorf("%s: %s leads nowhere", path, match[1])
			}
		}
	}
}

// resolves checks the file of a relative link and, in a Markdown file, the heading.
func resolves(documents map[string]string, from, link string) bool {
	target, heading, _ := strings.Cut(link, "#")

	path := from
	if target != "" {
		path = filepath.Join(filepath.Dir(from), target)
	}

	if heading != "" {
		return anchors(documents[path])[heading]
	}

	_, err := os.Stat(path)

	return err == nil
}

// anchors returns the names that GitHub gives to headings.
func anchors(content string) map[string]bool {
	names := map[string]bool{}

	for _, match := range headingPattern.FindAllStringSubmatch(fencePattern.ReplaceAllString(content, ""), -1) {
		name := regexp.MustCompile(`[^\p{L}\p{N} _-]`).ReplaceAllString(strings.ToLower(match[1]), "")
		names[strings.ReplaceAll(name, " ", "-")] = true
	}

	return names
}

func TestDocumentationJSON(t *testing.T) {
	t.Parallel()

	for path, content := range pages(t) {
		for _, match := range fencePattern.FindAllStringSubmatch(content, -1) {
			if match[1] == "json" && !json.Valid([]byte(match[2])) {
				t.Errorf("%s has invalid JSON:\n%s", path, match[2])
			}
		}
	}
}

// Go does not pick a release candidate by itself.
func TestInstallCommandsNameAVersion(t *testing.T) {
	t.Parallel()

	for path, content := range pages(t) {
		for _, command := range installPattern.FindAllString(content, -1) {
			if !versionPattern.MatchString(command) {
				t.Errorf("%s: no version in %q", path, command)
			}
		}
	}
}

// Modules from different releases may not fit together.
func TestPagesNameOneRelease(t *testing.T) {
	t.Parallel()

	documents := pages(t)
	delete(documents, "CONTRIBUTING.md") // The release steps use an example version.

	versions := map[bool]map[string]string{false: {}, true: {}} // By experimental or not, then by version.

	for path, content := range documents {
		for _, match := range versionPattern.FindAllStringSubmatch(content, -1) {
			versions[strings.HasPrefix(match[1], "/experimental/")][match[2]] = path
		}
	}

	if len(versions[false]) != 1 || len(versions[true]) != 1 {
		t.Errorf("the pages name different versions: %v", versions)
	}
}

func TestTutorialShowsTheRealProgram(t *testing.T) {
	t.Parallel()

	program, err := os.ReadFile("examples/tutorial/main.go")
	if err != nil {
		t.Fatal(err)
	}

	_, code, _ := strings.Cut(string(program), "\npackage main\n")

	guide, err := os.ReadFile("docs/getting-started.md")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(guide), "```go\npackage main\n"+code+"```\n") {
		t.Error("docs/getting-started.md differs from examples/tutorial/main.go")
	}
}
