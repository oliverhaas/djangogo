package orm

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// valuesItems returns the SELECT list of a Values or ValuesList query and the
// key of each item. Without requested keys it selects every field of the
// model and every annotation that existed when Values was called. Annotations
// added afterwards are always appended.
func (c *compiler) valuesItems() ([]selectItem, []string, error) {
	spec := c.q.values
	var (
		items []selectItem
		keys  []string
	)
	have := make(map[string]bool)
	add := func(key string, it selectItem) {
		items = append(items, it)
		keys = append(keys, key)
		have[key] = true
	}
	if len(spec.keys) == 0 {
		// The Select columns of Extra come first, as in Django's
		// ValuesIterable.
		for _, name := range c.extraNames {
			add(name, selectItem{node: c.extras[name], alias: name})
		}
		for _, f := range c.q.model.fields {
			add(attname(f), selectItem{node: c.baseColumn(f)})
		}
		for _, name := range c.selectedAnnots(c.annotNames[:spec.annotated]) {
			add(name, selectItem{node: c.annots[name], alias: name})
		}
	}
	names := c.pathNames()
	if len(c.selectedAnnots(c.annotNames[:spec.annotated])) == 0 {
		// Without annotations, Django's add_fields lists the Select
		// columns of Extra among the choices of the error.
		names.extra = c.extraNames
	}
	for _, key := range spec.keys {
		if slices.Contains(spec.extraKeys, key) {
			add(key, selectItem{node: c.extras[key], alias: key})
			continue
		}
		if n, ok := c.annots[key]; ok {
			if c.aliases[key] {
				return nil, nil, &FieldError{
					Model:   c.q.model.Name(),
					Message: "cannot select the '" + key + "' alias; use Annotate to promote it",
				}
			}
			it := selectItem{node: n}
			if !have[key] {
				it.alias = key
			}
			add(key, it)
			continue
		}
		if n, ok, err := c.annotationTransform(key); ok || err != nil {
			if err != nil {
				return nil, nil, err
			}
			add(key, selectItem{node: n, alias: key})
			continue
		}
		p, err := resolveFieldPath(c.q.model, key, names)
		if err != nil {
			return nil, nil, err
		}
		n, err := c.keyNode(p)
		if err != nil {
			return nil, nil, err
		}
		it := selectItem{node: n}
		if _, isColumn := n.(colNode); !isColumn {
			// A transform is selected under its key, as Django selects
			// every values() item, so that GROUP BY and ORDER BY can
			// refer to it.
			it.alias = key
		}
		add(key, it)
	}
	for _, name := range c.selectedAnnots(c.annotNames[spec.annotated:]) {
		if !have[name] {
			add(name, selectItem{node: c.annots[name], alias: name})
		}
	}
	return items, keys, nil
}

// valuesRows runs the Values query and returns its keys and rows, each value
// converted to the Go type of its field or expression.
func (q *query) valuesRows(ctx context.Context) ([]string, [][]any, error) {
	keys, stmt, err := q.at(ctx).valuesStmt()
	if errors.Is(err, errEmptyResultSet) {
		return keys, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if err := q.lockErr(ctx); err != nil {
		return nil, nil, err
	}
	w := newSQLWriter(q.db.Dialect())
	stmt.render(w)
	rows, err := q.db.conn(ctx).QueryContext(ctx, w.String(), w.args...)
	if err != nil {
		return nil, nil, fmt.Errorf("orm: query %s: %w", q.model.Name(), err)
	}
	defer func() { _ = rows.Close() }()

	var out [][]any
	for rows.Next() {
		// The statement may select hidden ordering columns after the keys.
		raw := make([]any, len(stmt.items))
		targets := make([]any, len(raw))
		for i := range raw {
			targets[i] = &raw[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, nil, fmt.Errorf("orm: scan %s: %w", q.model.Name(), err)
		}
		row := make([]any, len(keys))
		for i := range keys {
			row[i], err = convertNodeValue(q.db.dialect, raw[i], stmt.items[i].node)
			if err != nil {
				return nil, nil, fmt.Errorf("orm: scan %s: %s: %w", q.model.Name(), keys[i], err)
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("orm: scan %s: %w", q.model.Name(), err)
	}
	return keys, out, nil
}

// valuesStmt returns the keys of the Values query and its statement, which
// selects the keys first. It reports errEmptyResultSet, with the keys, when
// the query matches no row.
func (q *query) valuesStmt() ([]string, *selectStmt, error) {
	if q.combinator != "" {
		cs, err := q.compound(nil, partRows, true)
		if cs == nil {
			return nil, nil, err
		}
		return cs.keys, cs.stmt, err
	}
	c, err := q.compile()
	if err != nil {
		return nil, nil, err
	}
	items, keys, err := c.valuesItems()
	if err != nil {
		return nil, nil, err
	}
	lockOf, err := c.lockTables(nil)
	if err != nil {
		return nil, nil, err
	}
	stmt, err := c.build(items, true)
	if err != nil {
		return nil, nil, err
	}
	stmt.lockOf = lockOf
	if c.empty {
		return keys, stmt, errEmptyResultSet
	}
	return keys, stmt, nil
}

// ValuesQuerySet is a queryset whose rows are maps from key to value, the
// counterpart of Django's values(). Build one with QuerySet.Values.
//
// A value has the Go type of its field: int64 for an integer or a foreign
// key, string, bool, or time.Time, and nil for NULL. For the type of an
// annotation see Aggregate.
type ValuesQuerySet struct {
	q *query
}

// subquery exposes the query, so that a one-column ValuesQuerySet can be the
// value of an "in" lookup.
func (vs *ValuesQuerySet) subquery() *query { return vs.q }

// Filter returns a clone restricted by the conditions; see QuerySet.Filter.
func (vs *ValuesQuerySet) Filter(args ...any) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.filter(args, false)}
}

// Exclude returns a clone without the matching rows; see QuerySet.Exclude.
func (vs *ValuesQuerySet) Exclude(args ...any) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.filter(args, true)}
}

// OrderBy returns a clone with the keys and expressions appended to the
// ordering; see QuerySet.OrderBy.
func (vs *ValuesQuerySet) OrderBy(terms ...any) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.orderByArgs(terms)}
}

// Annotate returns a clone with the named expressions added to every row. An
// aggregate added after Values groups the rows by the Values keys; see
// QuerySet.Annotate.
func (vs *ValuesQuerySet) Annotate(args ...any) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.annotate(args)}
}

// Alias returns a clone with named expressions that the rows do not
// select; see QuerySet.Alias.
func (vs *ValuesQuerySet) Alias(args ...any) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.alias(args)}
}

// Values returns a clone that selects the given keys instead, Django's
// values() on a values() queryset. After an aggregate annotation the rows
// stay grouped by the keys of the earlier Values, so
//
//	orm.Query[Book](db).Values("publisher").Annotate("n", orm.Count("pk")).Values("n")
//
// returns the number of books of each publisher without the publisher.
func (vs *ValuesQuerySet) Values(keys ...string) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.withValues(keys)}
}

// ValuesList returns a clone whose rows are slices of the values of fields,
// keys and expressions, Django's values_list() on a values() queryset; see
// QuerySet.ValuesList. An aggregate annotation keeps the rows grouped by the
// keys of the earlier Values; see Values.
func (vs *ValuesQuerySet) ValuesList(fields ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vs.q.withValuesList(fields)}
}

// Ordered reports whether the rows come in a defined order; see
// QuerySet.Ordered.
func (vs *ValuesQuerySet) Ordered() bool {
	return vs.q.ordered()
}

// None returns a clone that matches no row; see QuerySet.None.
func (vs *ValuesQuerySet) None() *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.setNone()}
}

// Distinct returns a clone that removes duplicate rows, or with fields
// keeps one row for each value of them; see QuerySet.Distinct.
func (vs *ValuesQuerySet) Distinct(fields ...string) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.withDistinct(fields)}
}

// Limit returns a clone capped to at most n rows; see QuerySet.Limit.
func (vs *ValuesQuerySet) Limit(n int) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.withLimit(n)}
}

// Offset returns a clone that skips the first n rows; see QuerySet.Offset.
func (vs *ValuesQuerySet) Offset(n int) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.withOffset(n)}
}

// All runs the query and returns one map per row.
func (vs *ValuesQuerySet) All(ctx context.Context) ([]map[string]any, error) {
	keys, rows, err := vs.q.valuesRows(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		m := make(map[string]any, len(keys))
		for k, key := range keys {
			m[key] = row[k]
		}
		out[i] = m
	}
	return out, nil
}

// Get returns the single row matching the queryset, with any arguments
// applied as additional Filter conditions; see QuerySet.Get.
func (vs *ValuesQuerySet) Get(ctx context.Context, args ...any) (map[string]any, error) {
	matching, limit := vs.q.getQuery(args)
	rows, err := (&ValuesQuerySet{q: matching}).All(ctx)
	if err != nil {
		return nil, err
	}
	return singleRow(vs.q.model, rows, limit)
}

// First returns the first row of the queryset, ordered by primary key when
// the queryset has no ordering; see QuerySet.First. An unordered queryset
// that groups by keys without the primary key for an aggregate is an
// error, as Django's first() raises a TypeError: its first row is not
// defined.
func (vs *ValuesQuerySet) First(ctx context.Context) (map[string]any, error) {
	return vs.firstRow(ctx, "First", false)
}

// Last returns the last row of the queryset, the first row of the reversed
// ordering; see QuerySet.Last. It refuses an unordered queryset that
// groups as First does.
func (vs *ValuesQuerySet) Last(ctx context.Context) (map[string]any, error) {
	return vs.firstRow(ctx, "Last", true)
}

// firstRow implements First and Last.
func (vs *ValuesQuerySet) firstRow(ctx context.Context, method string, last bool) (map[string]any, error) {
	rows, err := (&ValuesQuerySet{q: vs.q.firstQuery(method, last)}).All(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, doesNotExist(vs.q.model)
	}
	return rows[0], nil
}

// Count returns the number of rows the query yields.
func (vs *ValuesQuerySet) Count(ctx context.Context) (int64, error) {
	return vs.q.count(ctx)
}

// Update writes the assignments to the rows the query matches, as
// QuerySet.Update does; the keys of Values play no part in it.
func (vs *ValuesQuerySet) Update(ctx context.Context, assignments ...any) (int64, error) {
	return vs.q.update(ctx, assignments)
}

// ValuesListQuerySet is a queryset whose rows are slices of values in key
// order, the counterpart of Django's values_list(). Build one with
// QuerySet.ValuesList. The values have the types described at ValuesQuerySet.
type ValuesListQuerySet struct {
	q *query
}

// subquery exposes the query, so that a one-column ValuesListQuerySet can be
// the value of an "in" lookup.
func (vl *ValuesListQuerySet) subquery() *query { return vl.q }

// Filter returns a clone restricted by the conditions; see QuerySet.Filter.
func (vl *ValuesListQuerySet) Filter(args ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.filter(args, false)}
}

// Exclude returns a clone without the matching rows; see QuerySet.Exclude.
func (vl *ValuesListQuerySet) Exclude(args ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.filter(args, true)}
}

// OrderBy returns a clone with the keys and expressions appended to the
// ordering; see QuerySet.OrderBy.
func (vl *ValuesListQuerySet) OrderBy(terms ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.orderByArgs(terms)}
}

// Annotate returns a clone with the named expressions added to every row; see
// ValuesQuerySet.Annotate.
func (vl *ValuesListQuerySet) Annotate(args ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.annotate(args)}
}

// Alias returns a clone with named expressions that the rows do not
// select; see QuerySet.Alias.
func (vl *ValuesListQuerySet) Alias(args ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.alias(args)}
}

// Values returns a clone whose rows are maps of the given keys, Django's
// values() on a values_list() queryset; see ValuesQuerySet.Values.
func (vl *ValuesListQuerySet) Values(keys ...string) *ValuesQuerySet {
	return &ValuesQuerySet{q: vl.q.withValues(keys)}
}

// ValuesList returns a clone that selects fields, keys and expressions,
// instead; see QuerySet.ValuesList.
func (vl *ValuesListQuerySet) ValuesList(fields ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.withValuesList(fields)}
}

// Ordered reports whether the rows come in a defined order; see
// QuerySet.Ordered.
func (vl *ValuesListQuerySet) Ordered() bool {
	return vl.q.ordered()
}

// None returns a clone that matches no row; see QuerySet.None.
func (vl *ValuesListQuerySet) None() *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.setNone()}
}

// Distinct returns a clone that removes duplicate rows, or with fields
// keeps one row for each value of them; see QuerySet.Distinct.
func (vl *ValuesListQuerySet) Distinct(fields ...string) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.withDistinct(fields)}
}

// Limit returns a clone capped to at most n rows; see QuerySet.Limit.
func (vl *ValuesListQuerySet) Limit(n int) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.withLimit(n)}
}

// Offset returns a clone that skips the first n rows; see QuerySet.Offset.
func (vl *ValuesListQuerySet) Offset(n int) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.withOffset(n)}
}

// All runs the query and returns one slice per row.
func (vl *ValuesListQuerySet) All(ctx context.Context) ([][]any, error) {
	_, rows, err := vl.q.valuesRows(ctx)
	return rows, err
}

// Flat runs the query and returns the first selected value of every row, like
// Django's values_list(flat=True). It is an error when ValuesList was called
// with more than one key.
func (vl *ValuesListQuerySet) Flat(ctx context.Context) ([]any, error) {
	if err := vl.flatErr(); err != nil {
		return nil, err
	}
	_, rows, err := vl.q.valuesRows(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(rows))
	for i, row := range rows {
		out[i] = row[0]
	}
	return out, nil
}

// FlatIterator returns the first selected value of each row one at a time,
// Django's values_list(flat=True).iterator(); see Flat and Iterator.
func (vl *ValuesListQuerySet) FlatIterator(ctx context.Context, chunkSize int) iter.Seq2[any, error] {
	return func(yield func(any, error) bool) {
		if err := vl.flatErr(); err != nil {
			yield(nil, err)
			return
		}
		for row, err := range vl.Iterator(ctx, chunkSize) {
			if err != nil {
				yield(nil, err)
				return
			}
			if !yield(row[0], nil) {
				return
			}
		}
	}
}

// flatErr returns the error of Flat when ValuesList was called with more
// than one key.
func (vl *ValuesListQuerySet) flatErr() error {
	if vl.q.values != nil && len(vl.q.values.keys) > 1 {
		return errors.New("orm: Flat is not valid when ValuesList is called with more than one field")
	}
	return nil
}

// withValuesList is withValues for the fields of ValuesList, keys and
// expressions, Django's values_list(*fields). An expression is annotated
// under its default alias followed by a counter, such as "id__count1", or
// under the name of its kind with the counter, such as "f1" for an F, and
// a key given twice is selected again under such a name. The counter skips
// the names of the keys.
func (q *query) withValuesList(fields []any) *query {
	names := map[string]bool{}
	for _, field := range fields {
		if key, ok := field.(string); ok {
			names[key] = false
		}
	}
	keys := make([]string, 0, len(fields))
	var annotations []any
	counter := 1
	for _, field := range fields {
		var name string
		var expr any
		seen := false
		switch v := field.(type) {
		case string:
			name, seen = v, names[v]
			if seen {
				expr = F(v)
			}
		case Expr:
			name, expr, seen = v.valuesListName(), v, true
		case Cond:
			name, expr, seen = "q", v, true
		default:
			cp := q.clone()
			cp.setErr(fmt.Errorf("orm: ValuesList takes keys and expressions, got %T", field))
			return cp
		}
		if seen {
			prefix := name
			for {
				name = prefix + strconv.Itoa(counter)
				if _, taken := names[name]; !taken {
					break
				}
				counter++
			}
		}
		if expr != nil {
			annotations = append(annotations, name, expr)
		}
		names[name] = true
		keys = append(keys, name)
	}
	if len(annotations) > 0 {
		q = q.annotate(annotations)
	}
	return q.withValues(keys)
}

// valuesListName returns the name that ValuesList gives e before the
// counter: the default alias of an aggregate, as Django's default_alias, or
// the lowercased name of the Django class of e. Go: an aggregate without a
// default alias is named after its function, where Django refuses it with
// "Complex expressions require an alias."
func (e Expr) valuesListName() string {
	if name, ok := e.defaultAlias(); ok {
		return name
	}
	switch e.kind {
	case exprAggregate:
		return strings.ToLower(aggregateName(e.fn))
	case exprField:
		return "f"
	case exprValue:
		return "value"
	case exprBinary:
		return "combinedexpression"
	case exprFunc, exprCall, exprWindowFunc:
		if e.fn != "" {
			return strings.ToLower(e.fn)
		}
	case exprCast:
		return "cast"
	case exprCase:
		return "case"
	case exprSubquery:
		return "subquery"
	case exprWindow:
		return "window"
	case exprRawSQL:
		return "rawsql"
	case exprCond:
		return "q"
	}
	return "expression"
}

// Get returns the single row matching the queryset, with any arguments
// applied as additional Filter conditions; see QuerySet.Get.
func (vl *ValuesListQuerySet) Get(ctx context.Context, args ...any) ([]any, error) {
	matching, limit := vl.q.getQuery(args)
	rows, err := (&ValuesListQuerySet{q: matching}).All(ctx)
	if err != nil {
		return nil, err
	}
	return singleRow(vl.q.model, rows, limit)
}

// First returns the first row of the queryset, with the ordering of
// ValuesQuerySet.First.
func (vl *ValuesListQuerySet) First(ctx context.Context) ([]any, error) {
	return vl.firstRow(ctx, "First", false)
}

// Last returns the last row of the queryset, with the ordering of
// ValuesQuerySet.Last.
func (vl *ValuesListQuerySet) Last(ctx context.Context) ([]any, error) {
	return vl.firstRow(ctx, "Last", true)
}

// firstRow implements First and Last.
func (vl *ValuesListQuerySet) firstRow(ctx context.Context, method string, last bool) ([]any, error) {
	rows, err := (&ValuesListQuerySet{q: vl.q.firstQuery(method, last)}).All(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, doesNotExist(vl.q.model)
	}
	return rows[0], nil
}

// firstQuery returns q ordered and limited to the row that First returns,
// or Last when last is set: q in its ordering, or by primary key when it
// has none. An unordered query that groups by Values keys without the
// primary key gets an error that names method, as Django's
// _check_ordering_first_last_queryset_aggregation raises one.
func (q *query) firstQuery(method string, last bool) *query {
	cp := q
	if !q.ordered() {
		if q.groupsWithoutPK() {
			cp = q.clone()
			cp.setErr(fmt.Errorf("orm: cannot use %s on an unordered queryset performing aggregation; "+
				"add an ordering with OrderBy", method))
			return cp
		}
		cp = q.orderBy([]string{"pk"})
	}
	if last {
		cp = cp.reversed()
	}
	cp = cp.clone()
	cp.limit = 1
	return cp
}

// groupsWithoutPK reports whether q groups its rows for an aggregate by the
// keys of Values and none of them is the primary key, Django's group_by
// tuple without the primary key.
func (q *query) groupsWithoutPK() bool {
	v := q.values
	if v == nil || !v.groups || len(v.keys) == 0 || !q.hasAggregates() {
		return false
	}
	for _, key := range slices.Concat(v.groupKeys, v.keys) {
		if f, ok := lookupField(q.model, key); ok && f == q.model.pk {
			return false
		}
	}
	return true
}

// Count returns the number of rows the query yields.
func (vl *ValuesListQuerySet) Count(ctx context.Context) (int64, error) {
	return vl.q.count(ctx)
}

// Update writes the assignments to the rows the query matches, as
// QuerySet.Update does; the keys of ValuesList play no part in it.
func (vl *ValuesListQuerySet) Update(ctx context.Context, assignments ...any) (int64, error) {
	return vl.q.update(ctx, assignments)
}

// Pluck returns the values of one key for every row of qs, typed as V: the
// typed form of ValuesList(key).Flat. The key may span relations or name an
// annotation.
//
//	names, err := orm.Pluck[string](ctx, orm.Query[Author](db).OrderBy("name"), "name")
//
// V must match the type of the key (see ValuesQuerySet) or, for a number, be
// another numeric type. NULL becomes the zero value of V; use ValuesList to
// tell NULL apart.
func Pluck[V, T any](ctx context.Context, qs *QuerySet[T], key string) ([]V, error) {
	vals, err := qs.ValuesList(key).Flat(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]V, len(vals))
	for i, v := range vals {
		if v == nil {
			continue
		}
		typed, err := convertTo[V](v)
		if err != nil {
			return nil, fmt.Errorf("orm: Pluck %q: %w", key, err)
		}
		out[i] = typed
	}
	return out, nil
}

// convertTo returns v as a V. A value of another numeric type is converted;
// anything else must already be a V.
func convertTo[V any](v any) (V, error) {
	if typed, ok := v.(V); ok {
		return typed, nil
	}
	var zero V
	rv := reflect.ValueOf(v)
	rt := reflect.TypeFor[V]()
	if isNumeric(rv.Kind()) && isNumeric(rt.Kind()) {
		return rv.Convert(rt).Interface().(V), nil
	}
	return zero, fmt.Errorf("cannot use a %T value as %s", v, rt)
}

// isNumeric reports whether k is an integer or floating-point kind.
func isNumeric(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}
