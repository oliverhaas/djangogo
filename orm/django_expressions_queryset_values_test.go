package orm_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The tests in this file port Django's tests/expressions/test_queryset_values.py.
// Django's values(salary=F(...)) is Annotate("salary", F(...)).Values("salary")
// in Go, because Values takes only keys.

// Ported from Django: tests/expressions/test_queryset_values.py::ValuesExpressionsTests.test_values_expression
func TestValuesExpression(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		qs := orm.Query[expCompany](db).Annotate("salary", orm.F("ceo__salary")).
			Values("salary").OrderBy("salary")
		assertValues(t, qs, []map[string]any{
			{"salary": int64(10)}, {"salary": int64(20)}, {"salary": int64(30)},
		})
	})
}

// No Go counterpart: tests/expressions/test_queryset_values.py::ValuesExpressionsTests.test_values_expression_containing_percent_sign_deprecation_warns_once:
// Go has no deprecation warnings, and the ORM quotes every alias.

// Ported from Django: tests/expressions/test_queryset_values.py::ValuesExpressionsTests.test_values_expression_alias_sql_injection
func TestValuesExpressionAliasSQLInjection(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		crafted := anCraftedAliases()
		crafted[0] = `injected_name" from "expressions_company"; --`
		for _, name := range crafted {
			_, err := orm.Query[expCompany](db).Annotate(name, orm.F("ceo__salary")).
				Values(name).All(context.Background())
			assertErrorContains(t, err, anAliasInjectionMsg)
		}
	})
}

// Ported from Django: tests/expressions/test_queryset_values.py::ValuesExpressionsTests.test_values_expression_alias_sql_injection_json_field
//
// Go: a Values key is a field path, not an alias. The ORM quotes the column
// alias and writes the JSON key as an SQL string literal, so the crafted key
// is an ordinary key that no row holds. The query runs and returns NULL.
func TestValuesExpressionAliasSQLInjectionJSONField(t *testing.T) {
	models := []any{djangotest.App("expressions", &expJSONFieldModel{})}
	djangotest.EachDB(t, models, func(t *testing.T, db *orm.DB) {
		ctx := context.Background()
		create(t, db, &expJSONFieldModel{Data: json.RawMessage(`{"key": 1}`)})
		key := `data__injected_name" from "expressions_company"; --`
		rows, err := orm.Query[expJSONFieldModel](db).Values(key).All(ctx)
		if err != nil {
			t.Fatalf("Values: %v", err)
		}
		djangotest.AssertEqual(t, rows, []map[string]any{{key: nil}})
		list, err := orm.Query[expJSONFieldModel](db).ValuesList(key).All(ctx)
		if err != nil {
			t.Fatalf("ValuesList: %v", err)
		}
		djangotest.AssertEqual(t, list, [][]any{{nil}})
	})
}

// Ported from Django: tests/expressions/test_queryset_values.py::ValuesExpressionsTests.test_values_expression_group_by
func TestValuesExpressionGroupBy(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		create(t, db, &expEmployee{Firstname: "Joe", Lastname: "Jones", Salary: 2})
		joes := orm.Query[expEmployee](db).Filter("firstname", "Joe")
		// The annotation comes before Values, so the rows are grouped by id,
		// not by firstname.
		assertValues(t, joes.Annotate("sum_salary", orm.Sum("salary")).
			Values("firstname", "sum_salary").OrderBy("sum_salary"), []map[string]any{
			{"firstname": "Joe", "sum_salary": int64(2)},
			{"firstname": "Joe", "sum_salary": int64(10)},
		})
		assertValues(t, joes.Values("firstname").Annotate("sum_salary", orm.Sum("salary")),
			[]map[string]any{{"firstname": "Joe", "sum_salary": int64(12)}})
	})
}

// Ported from Django: tests/expressions/test_queryset_values.py::ValuesExpressionsTests.test_chained_values_with_expression
func TestChainedValuesWithExpression(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		create(t, db, &expEmployee{Firstname: "Joe", Lastname: "Jones", Salary: 2})
		joes := orm.Query[expEmployee](db).Filter("firstname", "Joe").Values("firstname")
		assertValues(t, joes.Annotate("sum_salary", orm.Sum("salary")).Values("firstname", "sum_salary"),
			[]map[string]any{{"firstname": "Joe", "sum_salary": int64(12)}})
		assertValues(t, joes.Annotate("sum_salary", orm.Sum("salary")).Values("sum_salary"),
			[]map[string]any{{"sum_salary": int64(12)}})
	})
}

// Ported from Django: tests/expressions/test_queryset_values.py::ValuesExpressionsTests.test_values_list_expression
func TestValuesListExpression(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		vl := orm.Query[expCompany](db).Annotate("ceo_salary", orm.F("ceo__salary")).
			ValuesList("name", "ceo_salary").OrderBy("name")
		assertValuesList(t, vl, [][]any{
			{"Example Inc.", int64(10)}, {"Foobar Ltd.", int64(20)}, {"Test GmbH", int64(30)},
		})
	})
}

// Ported from Django: tests/expressions/test_queryset_values.py::ValuesExpressionsTests.test_values_list_expression_flat
func TestValuesListExpressionFlat(t *testing.T) {
	djangotest.EachDB(t, expModels(), func(t *testing.T, db *orm.DB) {
		expSetUpBasic(t, db)
		vl := orm.Query[expCompany](db).Annotate("ceo_salary", orm.F("ceo__salary")).
			ValuesList("ceo_salary").OrderBy("ceo_salary")
		assertFlat(t, vl, []any{int64(10), int64(20), int64(30)})
	})
}
