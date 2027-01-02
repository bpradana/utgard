// Package route matches request paths against the collections an engine owns.
package route

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

var (
	errPath    = errors.New("path must be absolute, clean and literal")
	errOverlap = errors.New("paths overlap")
)

// Match describes an owned path. Item is true below a collection, and ID is then the last segment.
type Match struct {
	Index int
	Item  bool
	ID    string
}

// Table owns each collection path and every path exactly one segment below it.
type Table struct {
	collections map[string]int
}

// New returns a table whose matches refer to positions in paths.
func New(paths []string) (*Table, error) {
	table := &Table{collections: make(map[string]int, len(paths))}

	for index, collection := range paths {
		if !valid(collection) {
			return nil, fmt.Errorf("%q: %w", collection, errPath)
		}

		_, duplicate := table.collections[collection]
		if duplicate {
			return nil, fmt.Errorf("%q: %w", collection, errOverlap)
		}

		table.collections[collection] = index
	}

	for _, collection := range paths {
		parent := path.Dir(collection)

		_, overlap := table.collections[parent]
		if overlap {
			return nil, fmt.Errorf("%q and %q: %w", parent, collection, errOverlap)
		}
	}

	return table, nil
}

// Match reports whether the table owns a decoded request path.
func (t *Table) Match(requestPath string) (Match, bool) {
	index, ok := t.collections[requestPath]
	if ok {
		return Match{Index: index}, true
	}

	slash := strings.LastIndexByte(requestPath, '/')
	if slash < 0 {
		return Match{}, false
	}

	index, ok = t.collections[requestPath[:slash]]

	return Match{Index: index, Item: ok, ID: requestPath[slash+1:]}, ok
}

func valid(collection string) bool {
	literal := !strings.ContainsFunc(collection, func(r rune) bool {
		return r <= ' ' || r > '~' || strings.ContainsRune(`{}*?#%\`, r)
	})

	return literal && strings.HasPrefix(collection, "/") && collection != "/" && path.Clean(collection) == collection
}
