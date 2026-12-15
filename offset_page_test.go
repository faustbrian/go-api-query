package apiquery_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	apiquery "github.com/faustbrian/go-api-query/v5"
)

func offsetSchema(t testing.TB) *apiquery.Schema {
	t.Helper()
	schema, err := apiquery.NewSchema(apiquery.SchemaConfig{
		Resource: "orders", Revision: "orders-v1",
		Fields: []apiquery.FieldDefinition{{Name: "id", Type: apiquery.TypeString, Required: true}},
		Sorts:  []apiquery.SortDefinition{{Name: "id", Type: apiquery.TypeString, TieBreaker: true}},
		Pagination: apiquery.PaginationDefinition{
			Cursor: true, Offset: true, DefaultPageSize: 2, MaxOffset: 100,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func offsetPlan(t testing.TB, page apiquery.PageRequest) *apiquery.Plan {
	t.Helper()
	plan, err := apiquery.Compile(context.Background(), offsetSchema(t),
		apiquery.Request{Page: page}, apiquery.CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestBuildOffsetPageReportsPosition(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		offset int
		items  []string
		total  int
		want   apiquery.OffsetPageMeta
	}{
		{name: "first page with more", offset: 0, items: []string{"a", "b"}, total: 5,
			want: apiquery.OffsetPageMeta{Size: 2, Offset: 0, Total: 5, HasNext: true}},
		{name: "short last page", offset: 4, items: []string{"e"}, total: 5,
			want: apiquery.OffsetPageMeta{Size: 2, Offset: 4, Total: 5}},
		{name: "full page ending at total", offset: 3, items: []string{"d", "e"}, total: 5,
			want: apiquery.OffsetPageMeta{Size: 2, Offset: 3, Total: 5}},
		{name: "empty result", offset: 0, items: nil, total: 0,
			want: apiquery.OffsetPageMeta{Size: 2}},
		{name: "empty page past total", offset: 10, items: []string{}, total: 5,
			want: apiquery.OffsetPageMeta{Size: 2, Offset: 10, Total: 5}},
		{name: "rows deleted after count", offset: 0, items: []string{"a"}, total: 5,
			want: apiquery.OffsetPageMeta{Size: 2, Offset: 0, Total: 5, HasNext: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			plan := offsetPlan(t, apiquery.PageRequest{Mode: apiquery.PageOffset, Offset: test.offset})
			page, err := apiquery.BuildOffsetPage(plan, test.items, test.total)
			if err != nil {
				t.Fatalf("BuildOffsetPage() error = %v", err)
			}
			if page.Meta != test.want {
				t.Fatalf("Meta = %+v, want %+v", page.Meta, test.want)
			}
			if len(page.Items) != len(test.items) || page.Items == nil {
				t.Fatalf("Items = %#v, want a non-nil copy of %#v", page.Items, test.items)
			}
		})
	}
}

func TestBuildOffsetPageCopiesItemsAndEncodesEnvelope(t *testing.T) {
	t.Parallel()

	items := []string{"a", "b"}
	page, err := apiquery.BuildOffsetPage(offsetPlan(t, apiquery.PageRequest{Mode: apiquery.PageOffset}), items, 3)
	if err != nil {
		t.Fatal(err)
	}
	items[0] = "mutated"
	if page.Items[0] != "a" {
		t.Fatal("BuildOffsetPage() retained the caller's slice")
	}
	encoded, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"items":["a","b"],"page":{"size":2,"offset":0,"total":3,"has_next":true}}`; string(encoded) != want {
		t.Fatalf("JSON = %s, want %s", encoded, want)
	}

	empty, err := apiquery.BuildOffsetPage[string](offsetPlan(t, apiquery.PageRequest{Mode: apiquery.PageOffset}), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err = json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"items":[],"page":{"size":2,"offset":0,"total":0,"has_next":false}}`; string(encoded) != want {
		t.Fatalf("empty JSON = %s, want %s", encoded, want)
	}
}

func TestBuildOffsetPageRejectsInconsistentInput(t *testing.T) {
	t.Parallel()

	offset := offsetPlan(t, apiquery.PageRequest{Mode: apiquery.PageOffset, Offset: 2})
	for _, test := range []struct {
		name  string
		plan  *apiquery.Plan
		items []string
		total int
		code  apiquery.ErrorCode
		path  string
	}{
		{name: "nil plan", plan: nil, total: 0, code: apiquery.CodeInvalidElement, path: "plan"},
		{name: "cursor plan", plan: offsetPlan(t, apiquery.PageRequest{Mode: apiquery.PageCursor}),
			total: 0, code: apiquery.CodeUnsupported, path: "page.mode"},
		{name: "unpaginated plan", plan: offsetPlan(t, apiquery.PageRequest{}),
			total: 0, code: apiquery.CodeUnsupported, path: "page.mode"},
		{name: "more items than size", plan: offset, items: []string{"c", "d", "e"}, total: 9,
			code: apiquery.CodeLimitExceeded, path: "items"},
		{name: "negative total", plan: offset, total: -1, code: apiquery.CodeInvalidElement, path: "total"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			page, err := apiquery.BuildOffsetPage(test.plan, test.items, test.total)
			var violations *apiquery.Violations
			if !errors.As(err, &violations) {
				t.Fatalf("BuildOffsetPage() error = %v, want *Violations", err)
			}
			items := violations.Items()
			if len(items) != 1 || items[0].Code != test.code || items[0].Path != test.path {
				t.Fatalf("violations = %+v, want one %s at %s", items, test.code, test.path)
			}
			if page.Items != nil || page.Meta != (apiquery.OffsetPageMeta{}) {
				t.Fatalf("failed BuildOffsetPage() = %+v, want the zero page", page)
			}
		})
	}
}

func TestBuildOffsetPageReportsSnapshotInconsistency(t *testing.T) {
	t.Parallel()

	offset := offsetPlan(t, apiquery.PageRequest{Mode: apiquery.PageOffset, Offset: 2})
	for _, test := range []struct {
		name  string
		items []string
		total int
	}{
		{name: "total below items", items: []string{"c", "d"}, total: 3},
		{name: "total below offset", items: []string{"c"}, total: 1},
		{name: "total zero", items: []string{"c"}, total: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			page, err := apiquery.BuildOffsetPage(offset, test.items, test.total)
			if !errors.Is(err, apiquery.ErrOffsetPageInconsistent) {
				t.Fatalf("BuildOffsetPage() error = %v, want ErrOffsetPageInconsistent", err)
			}
			var violations *apiquery.Violations
			if errors.As(err, &violations) {
				t.Fatal("snapshot inconsistency was reported as a client Violation")
			}
			if page.Items != nil || page.Meta != (apiquery.OffsetPageMeta{}) {
				t.Fatalf("failed BuildOffsetPage() = %+v, want the zero page", page)
			}
		})
	}
}

func ExampleBuildOffsetPage() {
	schema, err := apiquery.NewSchema(apiquery.SchemaConfig{
		Resource: "orders", Revision: "orders-v1",
		Fields: []apiquery.FieldDefinition{{Name: "id", Type: apiquery.TypeString, Required: true}},
		Pagination: apiquery.PaginationDefinition{
			Offset: true, DefaultPageSize: 2, MaxOffset: 1000,
		},
	})
	if err != nil {
		fmt.Println("schema error")
		return
	}
	plan, err := apiquery.Compile(context.Background(), schema, apiquery.Request{
		Page: apiquery.PageRequest{Mode: apiquery.PageOffset, Offset: 2},
	}, apiquery.CompileOptions{})
	if err != nil {
		fmt.Println("compile error")
		return
	}

	// The handler reads the page and its total from one snapshot, for example
	// SELECT id, count(*) OVER () FROM orders WHERE ... ORDER BY id
	// LIMIT plan.Page().Size OFFSET plan.Page().Offset.
	rows := []string{"order-3", "order-4"}
	total := 5

	page, err := apiquery.BuildOffsetPage(plan, rows, total)
	if err != nil {
		fmt.Println("page error")
		return
	}
	body, _ := json.Marshal(page)
	fmt.Println(string(body))
	// Output: {"items":["order-3","order-4"],"page":{"size":2,"offset":2,"total":5,"has_next":true}}
}
