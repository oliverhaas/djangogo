package aggregationregress_test

import (
	"context"
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// approx is Django's Approximate: a number that equals val rounded to
// places decimal places.
type approx struct {
	val    float64
	places int
}

// number returns v as a rational number, and false for a value that is no
// number.
func number(v any) (*big.Rat, bool) {
	switch n := v.(type) {
	case int:
		return new(big.Rat).SetInt64(int64(n)), true
	case int64:
		return new(big.Rat).SetInt64(n), true
	case float64:
		r, ok := new(big.Rat).SetString(big.NewFloat(n).Text('g', -1))
		return r, ok
	case orm.Decimal:
		return n.Rat(), true
	}
	return nil, false
}

// match reports whether got equals want as Python's == compares them: an
// approx matches a nearby number, numbers of different types compare by
// value, and other values compare deeply.
func match(got, want any) bool {
	if a, ok := want.(approx); ok {
		r, ok := number(got)
		if !ok {
			return false
		}
		f, _ := r.Float64()
		return math.Abs(f-a.val) < 0.5*math.Pow(10, -float64(a.places))
	}
	g, gok := number(got)
	w, wok := number(want)
	if gok && wok {
		return g.Cmp(w) == 0
	}
	return reflect.DeepEqual(got, want)
}

// assertMap checks that got has exactly the keys of want, with values that
// match accepts.
func assertMap(t *testing.T, got, want map[string]any) {
	t.Helper()
	equal := len(got) == len(want)
	for k, w := range want {
		g, ok := got[k]
		equal = equal && ok && match(g, w)
	}
	if !equal {
		t.Errorf("values differ:\n got: %v\nwant: %v", got, want)
	}
}

// assertRows checks that got holds the rows of want in order, with values
// that match accepts.
func assertRows(t *testing.T, got, want [][]any) {
	t.Helper()
	equal := len(got) == len(want)
	for i := 0; equal && i < len(got); i++ {
		equal = len(got[i]) == len(want[i])
		for k := 0; equal && k < len(got[i]); k++ {
			equal = match(got[i][k], want[i][k])
		}
	}
	if !equal {
		t.Errorf("rows differ:\n got: %v\nwant: %v", got, want)
	}
}

// assertValues runs vs and checks its rows in order with assertMap.
func assertValues(t *testing.T, vs *orm.ValuesQuerySet, want []map[string]any) {
	t.Helper()
	got, err := vs.All(context.Background())
	if err != nil {
		t.Errorf("Values: %v", err)
		return
	}
	if len(got) != len(want) {
		t.Errorf("got %d rows, want %d:\n got: %v\nwant: %v", len(got), len(want), got, want)
		return
	}
	for i := range got {
		assertMap(t, got[i], want[i])
	}
}

// aggregate runs Aggregate and fails the test on an error.
func aggregate[T any](t *testing.T, qs *orm.QuerySet[T], args ...any) map[string]any {
	t.Helper()
	vals, err := qs.Aggregate(context.Background(), args...)
	if err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	return vals
}

// all runs qs and fails the test on an error.
func all[T any](t *testing.T, qs *orm.QuerySet[T]) []T {
	t.Helper()
	rows, err := qs.All(context.Background())
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	return rows
}

// annotated runs qs and returns the rows with their annotations.
func annotated[T any](t *testing.T, qs *orm.QuerySet[T]) []orm.Annotated[T] {
	t.Helper()
	rows, err := qs.AllAnnotated(context.Background())
	if err != nil {
		t.Fatalf("AllAnnotated: %v", err)
	}
	return rows
}

// count runs Count and fails the test on an error.
func count[T any](t *testing.T, qs *orm.QuerySet[T]) int64 {
	t.Helper()
	n, err := qs.Count(context.Background())
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	return n
}

// values runs vs and fails the test on an error.
func values(t *testing.T, vs *orm.ValuesQuerySet) []map[string]any {
	t.Helper()
	rows, err := vs.All(context.Background())
	if err != nil {
		t.Fatalf("Values: %v", err)
	}
	return rows
}

// names returns the name of each row of qs, Django's assertQuerySetEqual
// with lambda b: b.name.
func names[T any](t *testing.T, qs *orm.QuerySet[T], name func(T) string) []string {
	t.Helper()
	rows := all(t, qs)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = name(r)
	}
	return out
}

// named returns the name of each row of qs with the value of the annotation
// key, Django's lambda b: (b.name, b.<key>).
func named[T any](t *testing.T, qs *orm.QuerySet[T], name func(T) string, key string) [][]any {
	t.Helper()
	rows := annotated(t, qs)
	out := make([][]any, len(rows))
	for i, r := range rows {
		out[i] = []any{name(r.Object), r.Annotations[key]}
	}
	return out
}

// bookName returns the name of b.
func bookName(b Book) string { return b.Name }

// authorName returns the name of a.
func authorName(a Author) string { return a.Name }

// publisherName returns the name of p.
func publisherName(p Publisher) string { return p.Name }

// selectSQL runs fn and returns the SQL of the last SELECT that it ran,
// Django's str(qs.query).
func selectSQL(t *testing.T, db *orm.DB, fn func()) string {
	t.Helper()
	qc := djangotest.CaptureQueries(db)
	func() {
		defer qc.Stop()
		fn()
	}()
	queries := qc.Queries()
	for i := len(queries) - 1; i >= 0; i-- {
		if strings.HasPrefix(queries[i].SQL, "SELECT") {
			return queries[i].SQL
		}
	}
	t.Fatal("no SELECT ran")
	return ""
}

// groupBy returns the expressions of the GROUP BY clause of sql, Django's
// grouping of compiler.pre_sql_setup(), split at the top-level commas.
func groupBy(t *testing.T, sql string) []string {
	t.Helper()
	_, rest, ok := strings.Cut(sql, " GROUP BY ")
	if !ok {
		t.Fatalf("no GROUP BY in %s", sql)
	}
	for _, end := range []string{" HAVING ", " ORDER BY ", " LIMIT "} {
		rest, _, _ = strings.Cut(rest, end)
	}
	var out []string
	depth, start := 0, 0
	for i, r := range rest {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(rest[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(rest[start:]))
}

// assertErrorContains checks that err is an error whose text holds want,
// Django's assertRaisesMessage.
//
// Go: an error text starts in lower case and ends without a period, so want
// is compared in that form.
func assertErrorContains(t *testing.T, err error, want string) {
	t.Helper()
	want = strings.TrimSuffix(strings.ToLower(want[:1])+want[1:], ".")
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want one containing %q", err, want)
	}
}
