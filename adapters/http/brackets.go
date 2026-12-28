package apiqueryhttp

import (
	"net/url"
	"strings"
)

// FilterShape distinguishes a missing parameter from the two forms accepted
// by existing bracket-based endpoints. It does not indicate validity.
type FilterShape uint8

const (
	// FilterAbsent means the family is missing or the member has no values.
	FilterAbsent FilterShape = iota
	// FilterScalar means a bare filter key or an individual scalar member.
	FilterScalar
	// FilterArray means the bracket family or an explicit member array.
	FilterArray
)

// BracketFilters is a read-only view over an already decoded HTTP query.
// Convert url.Values directly. The caller must bound the request before
// decoding and must not mutate the map or its entries during a read.
// Lookups do not validate field names, authorize access or compile a query.
// For the strict JSON filter grammar, use Parse instead.
type BracketFilters url.Values

// Shape reports a bare filter key even when bracket keys are present too.
// Otherwise any key beginning with filter[ denotes the family, including
// unrecognized or incomplete names. Shape does not validate its members.
func (filters BracketFilters) Shape() FilterShape {
	if _, ok := filters["filter"]; ok {
		return FilterScalar
	}
	for key := range filters {
		if strings.HasPrefix(key, "filter[") {
			return FilterArray
		}
	}

	return FilterAbsent
}

// Lookup reads filter[name] for a literal, application-declared name.
// A filter[name][] key takes precedence over all scalar values. Otherwise
// the last scalar wins, including an explicit empty string. Unrelated names
// and nested keys are ignored. Only FilterScalar returns a meaningful value.
func (filters BracketFilters) Lookup(name string) (string, FilterShape) {
	key := "filter[" + name + "]"
	if _, array := filters[key+"[]"]; array {
		return "", FilterArray
	}
	entries := filters[key]
	if len(entries) == 0 {
		return "", FilterAbsent
	}

	return entries[len(entries)-1], FilterScalar
}
