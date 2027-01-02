package utgard

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

var errListName = errors.New(
	"list name must be unique, and only names of page, size, total and pages may have a dot",
)

// ListShape names the parts of a list response. When Data, Page, Size and Total are all empty, a list has the names
// data, page, page_size and total. Otherwise Data is required, and another empty name leaves that part out. A name
// such as "meta.total" puts the value in an object named meta.
type ListShape struct {
	// Bare returns an array without an envelope.
	Bare  bool   `json:"bare,omitempty"`
	Data  string `json:"data,omitempty"`
	Page  string `json:"page,omitempty"`
	Size  string `json:"size,omitempty"`
	Total string `json:"total,omitempty"`
	// Pages names the number of pages. It has no default name.
	Pages string `json:"pages,omitempty"`
	// PageQuery and SizeQuery name the query parameters. Empty uses page and page_size.
	PageQuery string `json:"pageQuery,omitempty"`
	SizeQuery string `json:"sizeQuery,omitempty"`
}

type pageRequest struct {
	number, size uint64
}

type listValue struct {
	name  string
	value uint64
}

// names returns the names that are set.
func (s ListShape) names() []string {
	all := []string{s.Data, s.Page, s.Size, s.Total, s.Pages}

	return slices.DeleteFunc(all, func(name string) bool { return name == "" })
}

func (s ListShape) validate() error {
	names := s.names()
	if len(names) == 0 {
		return nil
	}

	if s.Bare || s.Data == "" || strings.Contains(s.Data, ".") {
		return errListName
	}

	for position, name := range names {
		if !validListName(name) || slices.ContainsFunc(names[:position], func(other string) bool {
			return conflicts(name, other)
		}) {
			return fmt.Errorf("%q: %w", name, errListName)
		}
	}

	return nil
}

func validListName(name string) bool {
	group, child, nested := strings.Cut(name, ".")

	return group != "" && (!nested || (child != "" && !strings.Contains(child, ".")))
}

// conflicts reports equal names, and a name that is both a value and an object.
func conflicts(name, other string) bool {
	return name == other || strings.HasPrefix(name, other+".") || strings.HasPrefix(other, name+".")
}

// withDefaults fills in the default names in the casing of the profile.
func (s ListShape) withDefaults(profile HostProfile) ListShape {
	if !s.Bare && s.Data == "" {
		s.Data, s.Page, s.Size, s.Total = "data", "page", profile.fieldName("page_size"), "total"
	}

	if s.PageQuery == "" {
		s.PageQuery = "page"
	}

	if s.SizeQuery == "" {
		s.SizeQuery = profile.fieldName("page_size")
	}

	return s
}

func (s ListShape) parsePage(query url.Values) pageRequest {
	size := positive(query.Get(s.SizeQuery), defaultPageSize)

	return pageRequest{number: positive(query.Get(s.PageQuery), 1), size: min(size, maxPageSize)}
}

// wrap puts encoded records in the envelope, which starts with open. Plain values come before objects.
func (s ListShape) wrap(open, records []byte, page pageRequest, count uint64) []byte {
	if s.Bare {
		return records
	}

	body := append(strconv.AppendQuote(slices.Clone(open), s.Data), ':')
	body = append(body, records...)
	groups := map[string][]listValue{}

	var order []string

	for _, part := range []listValue{
		{s.Page, page.number}, {s.Size, page.size}, {s.Total, count}, {s.Pages, page.pages(count)},
	} {
		group, child, nested := strings.Cut(part.name, ".")

		switch {
		case part.name == "":
		case !nested:
			body = appendNumber(append(body, ','), part)
		default:
			if groups[group] == nil {
				order = append(order, group)
			}

			groups[group] = append(groups[group], listValue{child, part.value})
		}
	}

	for _, group := range order {
		body = appendGroup(append(body, ','), group, groups[group])
	}

	return append(body, '}')
}

func appendGroup(body []byte, name string, values []listValue) []byte {
	body = append(strconv.AppendQuote(body, name), ':', '{')

	for i, part := range values {
		if i > 0 {
			body = append(body, ',')
		}

		body = appendNumber(body, part)
	}

	return append(body, '}')
}

func appendNumber(body []byte, part listValue) []byte {
	return strconv.AppendUint(append(strconv.AppendQuote(body, part.name), ':'), part.value, 10)
}

func positive(text string, fallback uint64) uint64 {
	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil || value == 0 {
		return fallback
	}

	return value
}

// pages returns the number of pages that hold count records.
func (p pageRequest) pages(count uint64) uint64 {
	return (count + p.size - 1) / p.size
}

// bounds returns the first index of the page and the index after its last record.
func (p pageRequest) bounds(count uint64) (uint64, uint64) {
	if p.number-1 > count/p.size {
		return count, count
	}

	start := (p.number - 1) * p.size

	return min(start, count), min(start+p.size, count)
}
