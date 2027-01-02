package route_test

import (
	"strings"
	"testing"

	"github.com/bpradana/utgard/internal/route"
)

const (
	usersPath  = "/api/admin/users"
	parentPath = "/api/users"
)

func TestMatch(t *testing.T) {
	t.Parallel()

	table, err := route.New([]string{usersPath, "/api/admin/services", usersPath + "/export"}, isID)
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]route.Match{
		usersPath:               {Index: 0},
		"/api/admin/services":   {Index: 1},
		"/api/admin/users/id-7": {Index: 0, Item: true, ID: "id-7"},
		usersPath + "/export":   {Index: 2},
	} {
		got, ok := table.Match(path)
		if !ok || got != want {
			t.Errorf("Match(%q) = %+v, %v; want %+v", path, got, ok, want)
		}
	}

	for _, path := range []string{
		"", "/", "/api", "/api/admin", "/api/admin/user", "/api/admin/users2",
		"/api/admin/users/id-7/b", "/api/admin/users/", "/api/admin/users/login", "/api/admin/services/%2",
	} {
		got, ok := table.Match(path)
		if ok {
			t.Errorf("Match(%q) = %+v; want no match", path, got)
		}
	}
}

func TestNewRejects(t *testing.T) {
	t.Parallel()

	for name, paths := range map[string][]string{
		"empty":           {""},
		"root":            {"/"},
		"relative":        {"api/users"},
		"trailing slash":  {"/api/users/"},
		"dot segment":     {"/api/../users"},
		"double slash":    {"/api//users"},
		"pattern":         {"/api/{id}"},
		"wildcard":        {"/api/*"},
		"query":           {"/api/users?x=1"},
		"escape":          {"/api/%75sers"},
		"space":           {"/api/my users"},
		"duplicate":       {parentPath, parentPath},
		"child of parent": {parentPath, "/api/users/id-1"},
		"parent of child": {"/api/users/id-1", parentPath},
	} {
		_, err := route.New(paths, isID)
		if err == nil {
			t.Errorf("%s: %q was accepted", name, paths)
		}
	}
}

func isID(segment string) bool {
	return strings.HasPrefix(segment, "id-")
}

func FuzzMatch(f *testing.F) {
	table, err := route.New([]string{usersPath}, isID)
	if err != nil {
		f.Fatal(err)
	}

	f.Add(usersPath)
	f.Add("/api/admin/users/id-7/b")
	f.Fuzz(func(t *testing.T, path string) {
		match, ok := table.Match(path)
		if !ok {
			return
		}

		rebuilt := usersPath
		if match.Item {
			rebuilt += "/" + match.ID
		}

		if rebuilt != path {
			t.Fatalf("%q matched as %+v", path, match)
		}
	})
}
