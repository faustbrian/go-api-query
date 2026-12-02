package apiquerypostgres

import (
	"errors"
	"testing"

	apiquery "github.com/faustbrian/go-api-query/v5"
)

func TestCompileFilterFailsClosedForImpossiblePlanState(t *testing.T) {
	t.Parallel()

	compiler := &Compiler{mapping: Mapping{Filters: map[string]string{"value": "records.value"}}}
	arguments := []apiquery.Value{}
	invalidOperator := &apiquery.FilterExpr{Predicate: &apiquery.Predicate{Name: "value",
		Operator: apiquery.Operator("raw"), Values: []apiquery.Value{apiquery.StringValue("x")}}}
	if _, err := compiler.compileFilter(invalidOperator, &arguments); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid operator error = %v", err)
	}
	invalidLogic := &apiquery.FilterExpr{Logic: apiquery.Logic("raw"), Children: []apiquery.FilterExpr{
		{Predicate: &apiquery.Predicate{Name: "value", Operator: apiquery.OpEqual,
			Values: []apiquery.Value{apiquery.StringValue("x")}}},
	}}
	if _, err := compiler.compileFilter(invalidLogic, &arguments); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid logic error = %v", err)
	}
}

func TestComparisonOperatorRejectsNonComparisonOperators(t *testing.T) {
	t.Parallel()

	for _, operator := range []apiquery.Operator{apiquery.OpIn, apiquery.OpNotIn, apiquery.OpBetween,
		apiquery.OpIsNull, apiquery.OpContains, apiquery.OpStartsWith, apiquery.OpEndsWith,
		apiquery.Operator("raw")} {
		if value, exists := comparisonOperator(operator); exists || value != "" {
			t.Fatalf("comparisonOperator(%q) = %q, %v", operator, value, exists)
		}
	}
}
