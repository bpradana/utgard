// Package route matches request paths against the collections an engine owns.
package route

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

var (
	errPath    = errors.New("path must be absolute, clean and literal")
	errOverlap = errors.New("paths overlap")
)

// Collection is one owned path. A tree also owns every path below it.
type Collection struct {
	Path string
	Tree bool
}

// Match describes an owned path. Item is true for a record, and ID is then the last segment. Unknown is true for any
// other path inside a tree.
type Match struct {
	Index   int
	Item    bool
	ID      string
	Unknown bool
}

// Table owns each collection path, the record IDs one segment below it, and everything inside a tree.
type Table struct {
	exact map[string]int
	trees []tree
	isID  func(string) bool
}

type tree struct {
	prefix string
	index  int
}

// New returns a table whose matches refer to positions in collections. Only segments that satisfy isID are records, so
// other paths below an exact collection stay with the host.
func New(collections []Collection, isID func(string) bool) (*Table, error) {
	table := &Table{exact: make(map[string]int, len(collections)), trees: nil, isID: isID}

	for index, collection := range collections {
		if !valid(collection.Path) {
			return nil, fmt.Errorf("%q: %w", collection.Path, errPath)
		}

		_, duplicate := table.exact[collection.Path]
		if duplicate {
			return nil, fmt.Errorf("%q: %w", collection.Path, errOverlap)
		}

		table.exact[collection.Path] = index

		if collection.Tree {
			table.trees = append(table.trees, tree{prefix: collection.Path + "/", index: index})
		}
	}

	return table, table.checkNesting()
}

// Match reports whether the table owns a decoded request path.
func (t *Table) Match(requestPath string) (Match, bool) {
	index, ok := t.exact[requestPath]
	if ok {
		return Match{Index: index}, true
	}

	match, ok := t.matchItem(requestPath)
	if ok {
		return match, true
	}

	for _, owner := range t.trees {
		if strings.HasPrefix(requestPath, owner.prefix) {
			return Match{Index: owner.index, Unknown: true}, true
		}
	}

	return Match{}, false
}

func (t *Table) matchItem(requestPath string) (Match, bool) {
	slash := strings.LastIndexByte(requestPath, '/')
	if slash < 0 || !t.isID(requestPath[slash+1:]) {
		return Match{}, false
	}

	index, ok := t.exact[requestPath[:slash]]

	return Match{Index: index, Item: ok, ID: requestPath[slash+1:]}, ok
}

// checkNesting rejects a collection that is also a record of another collection or lies inside a tree.
func (t *Table) checkNesting() error {
	for collection := range t.exact {
		_, item := t.matchItem(collection)
		if item || t.insideTree(collection) {
			return fmt.Errorf("%q: %w", collection, errOverlap)
		}
	}

	return nil
}

func (t *Table) insideTree(collection string) bool {
	return slices.ContainsFunc(t.trees, func(owner tree) bool { return strings.HasPrefix(collection, owner.prefix) })
}

func valid(collection string) bool {
	literal := !strings.ContainsFunc(collection, func(r rune) bool {
		return r <= ' ' || r > '~' || strings.ContainsRune(`{}*?#%\`, r)
	})

	return literal && strings.HasPrefix(collection, "/") && collection != "/" && path.Clean(collection) == collection
}
