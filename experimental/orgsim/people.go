package orgsim

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/brianvoe/gofakeit/v7/data"
)

// directory assigns names without storing them. Two people get the same name only when every combination is in use.
type directory struct {
	first []string
	last  []string
}

type person struct {
	first string
	last  string
	round uint64 // The number of earlier people with this name.
}

func newDirectory() directory {
	return directory{first: simpleNames(data.Person["first"]), last: simpleNames(data.Person["last"])}
}

// simpleNames keeps names of ASCII letters that differ in an email address.
func simpleNames(names []string) []string {
	var kept []string

	seen := map[string]bool{}

	for _, name := range names {
		key := strings.ToLower(name)
		if !seen[key] && slug(name) == key {
			kept = append(kept, name)
			seen[key] = true
		}
	}

	return kept
}

// person returns the name at an index. The offset and step scatter the names and do not change for a collection.
func (d directory) person(offset, step, index uint64) person {
	surnames := nonnegative(len(d.last))
	names := nonnegative(len(d.first)) * surnames

	step %= names
	for commonDivisor(step, names) != 1 {
		step = (step + 1) % names
	}

	position := (offset%names + index%names*step) % names

	return person{first: d.first[position/surnames], last: d.last[position%surnames], round: index / names}
}

func commonDivisor(first, second uint64) uint64 {
	for second != 0 {
		first, second = second, first%second
	}

	return first
}

func (p person) name() string {
	return p.first + " " + p.last
}

// address returns the part of an email address before the @. A repeated name gets a number, starting with 2.
func (p person) address() string {
	address := strings.ToLower(p.first + "." + p.last)
	if p.round > 0 {
		address += strconv.FormatUint(p.round+1, 10)
	}

	return address
}

func (s *Source) person(entity string, index uint64) person {
	return s.people.person(s.hash(entity, 0, "name offset"), s.hash(entity, 0, "name step"), index)
}

func (s *Source) personName(entity string, index uint64) string {
	return s.person(entity, index).name()
}

func (s *Source) email(entity string, index uint64) string {
	return fmt.Sprintf("%s@%s", s.person(entity, index).address(), s.org.EmailDomain)
}

// slug keeps lowercase ASCII letters and digits.
func slug(text string) string {
	kept := strings.Map(func(char rune) rune {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			return char
		}

		return -1
	}, strings.ToLower(text))
	if kept == "" {
		return "company"
	}

	return kept
}
