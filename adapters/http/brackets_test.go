package apiqueryhttp

import (
	"net/url"
	"reflect"
	"testing"
)

func TestBracketFiltersUseDecodedKeys(t *testing.T) {
	t.Parallel()

	values, err := url.ParseQuery("other=1&filter%5Bday%5D=first&filter[day]=+second+&filter[omit]=&filter[bad]=%ZZ")
	if err == nil {
		t.Fatal("expected a partial query")
	}
	before := url.Values{
		"other":        {"1"},
		"filter[day]":  {"first", " second "},
		"filter[omit]": {""},
	}
	filters := BracketFilters(values)
	if filters.Shape() != FilterArray {
		t.Fatal("missing filter family")
	}
	if value, kind := filters.Lookup("day"); kind != FilterScalar || value != " second " {
		t.Fatalf("repeated value = %q, %v", value, kind)
	}
	if value, kind := filters.Lookup("omit"); kind != FilterScalar || value != "" {
		t.Fatalf("explicit empty = %q, %v", value, kind)
	}
	if value, kind := filters.Lookup("bad"); kind != FilterAbsent || value != "" {
		t.Fatalf("bad pair = %q, %v", value, kind)
	}
	if !reflect.DeepEqual(before, values) {
		t.Fatalf("query changed: %#v", values)
	}
}

func TestBracketFilterFamilyAndMemberShapes(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		values BracketFilters
		group  FilterShape
		field  FilterShape
		value  string
	}{
		{"missing", nil, FilterAbsent, FilterAbsent, ""},
		{"other", BracketFilters{"filters[id]": {"4"}, "filtering": {"3"}}, FilterAbsent, FilterAbsent, ""},
		{"name prefix", BracketFilters{"filter[incomplete": nil}, FilterArray, FilterAbsent, ""},
		{"nested", BracketFilters{"filter[id][0]": {"4"}}, FilterArray, FilterAbsent, ""},
		{"no entries", BracketFilters{"filter[id]": nil}, FilterArray, FilterAbsent, ""},
		{"scalar group", BracketFilters{"filter": {}, "filter[id]": {"4"}}, FilterScalar, FilterScalar, "4"},
		{"array beats scalar", BracketFilters{"filter[id]": {"3", "4"}, "filter[id][]": nil}, FilterArray, FilterArray, ""},
		{"empty array value", BracketFilters{"filter[id][]": {""}}, FilterArray, FilterArray, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := test.values.Shape(); got != test.group {
				t.Fatalf("family = %d, want %d", got, test.group)
			}
			value, kind := test.values.Lookup("id")
			if value != test.value || kind != test.field {
				t.Fatalf("member = (%q,%d), want (%q,%d)", value, kind, test.value, test.field)
			}
		})
	}
}

func TestBracketFiltersDoNotChangeStrictParsing(t *testing.T) {
	t.Parallel()
	if _, err := Parse("filter%5Bid%5D=one&filter%5Bid%5D=two", 256); err == nil {
		t.Fatal("strict parser accepted bracket filters")
	}
}

func FuzzBracketFilters(f *testing.F) {
	f.Add("filter%5Bid%5D=19&filter[id]=20", "id")
	f.Add("filter[id][]=A&filter[id]=B&filter[x]=%zz", "id")
	f.Add("filter=false&filter[label]=green", "label")
	f.Fuzz(func(t *testing.T, raw, name string) {
		if len(raw) > 4096 || len(name) > 128 {
			return
		}
		values, _ := url.ParseQuery(raw)
		view := BracketFilters(values)
		value, shape := view.Lookup(name)
		key := "filter[" + name + "]"
		scalars := values[key]
		switch shape {
		case FilterAbsent:
			if value != "" || len(scalars) != 0 || values.Has(key+"[]") {
				t.Fatal("lost supplied member")
			}
		case FilterScalar:
			if values.Has(key+"[]") || len(scalars) == 0 || value != scalars[len(scalars)-1] {
				t.Fatal("ambiguous scalar")
			}
		case FilterArray:
			if !values.Has(key+"[]") || value != "" {
				t.Fatal("array projected as a scalar")
			}
		default:
			t.Fatal("unknown shape")
		}
	})
}
