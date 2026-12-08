package orm

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// QuerySet is a lazy, immutable, clone-per-method query builder for model T.
// Chain methods never mutate their receiver; each returns a fresh clone. No
// SQL runs until a terminal method (All, Get, Count, ...) is called, and an
// error made while building, such as an unknown field, is reported there.
//
// A field is named by a key: the attribute name (Field.Attr, "created_at")
// or "pk" for the primary key, as Django's get_field; a column name names no
// field. A foreign key is addressed by its attribute ("author") or its
// attname ("author_id") alike. A key follows
// relations with a double underscore ("author__name"), and a filter key may
// end with a lookup ("author__name__icontains").
type QuerySet[T any] struct {
	q *query
}

// Query starts a new QuerySet for model T resolved from db's registry. For
// the struct of an abstract base model the queryset reports Django's
// "Manager isn't available; <name> is abstract" when it runs.
func Query[T any](db *DB) *QuerySet[T] {
	return hintedQuerySet[T](db, nil)
}

// hintedQuerySet is Query for a queryset whose routers get hints, Django's
// _hints.
func hintedQuerySet[T any](db *DB, hints Hints) *QuerySet[T] {
	return &QuerySet[T]{q: newTypedQuery(db, reflect.TypeFor[T](), hints)}
}

// newTypedQuery returns the query of hintedQuerySet for the model of the Go
// type t.
func newTypedQuery(db *DB, t reflect.Type, hints Hints) *query {
	m, ok := db.Registry().modelOfType(t)
	q := newHintedQuery(db, m, hints)
	if !ok {
		if _, abstract := abstractMeta(t); abstract {
			q.err = fmt.Errorf("orm: Manager isn't available; %s is abstract", structName(t)) //nolint:revive,staticcheck // The texts are Django's messages.
		} else {
			q.err = fmt.Errorf("orm: no model registered for %v", t)
		}
	}
	return q
}

// DB returns the handle the queryset runs on, Django's QuerySet.db: on a
// handle made by Routing, the database that the routers chose.
func (qs *QuerySet[T]) DB() *DB { return qs.q.db }

// withInstanceHint returns q whose routers get the hint "instance", obj, as
// Django's Model.save and Model.delete ask them. A query not started on a
// handle made by Routing returns itself.
func (q *query) withInstanceHint(obj any) *query {
	if q.routing == nil {
		return q
	}
	cp := q.clone()
	cp.hints = Hints{"instance": obj}
	return cp
}

// Model returns the metadata of T, Django's QuerySet.model, or nil when T is
// not a model of the registry.
func (qs *QuerySet[T]) Model() *Model { return qs.q.model }

// subquery exposes the query, so that a QuerySet can be the value of an "in"
// lookup: Filter("author__in", orm.Query[Author](db).Filter(...)).
func (qs *QuerySet[T]) subquery() *query { return qs.q }

// modelQuery returns the query of qs for AsModelQuerySet, nil for a nil qs.
func (qs *QuerySet[T]) modelQuery() *query {
	if qs == nil {
		return nil
	}
	return qs.q
}

// prefetchQuery exposes the underlying *query for Prefetch.QuerySet.
func (qs *QuerySet[T]) prefetchQuery() *query { return qs.q }

// SelectRelated returns a clone that loads the named foreign keys in the same
// query, with a JOIN, and stores each related object on its FK field. A name
// is the attribute of a forward foreign key ("author"); a double underscore
// follows further relations ("author__publisher"). The Go field name
// ("Author") is accepted for a single relation. A name that is not a forward
// foreign key is reported when the queryset runs.
//
// The JOIN is INNER for a non-null foreign key and LEFT OUTER for a nullable
// one, so a row without a related object is kept and its FK stays unloaded.
//
// The first name of a key can also be the name that Annotate or Alias gave a
// FilteredRelation. The related object of the relation is then cached under
// that name in the orm.RelCache of the row, which T must embed, and
// orm.PrefetchedOne reads it, nil for a row without one. A relation that
// crosses a multi-valued relation repeats the row for each related row, as
// in Django.
//
// SelectRelated() without names clears the relations of earlier calls, as
// Django's select_related(None) does. Django 6.1 deprecates select_related()
// without arguments, which follows every non-null foreign key.
func (qs *QuerySet[T]) SelectRelated(fields ...string) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.withSelectRelated(fields)}
}

// withSelectRelated returns a clone of q that loads the relations fields
// with a JOIN; see QuerySet.SelectRelated.
func (q *query) withSelectRelated(fields []string) *query {
	cp := q.clone()
	if err := q.combinedErr("select_related"); err != nil {
		cp.setErr(err)
		return cp
	}
	if len(fields) == 0 {
		cp.selectRelated = nil
		return cp
	}
	cp.selectRelated = append(cp.selectRelated, fields...)
	return cp
}

// PrefetchRelated returns a clone that loads the named relations using one
// batched IN query per relation level and caches the results on the returned
// model instances. Lookups may be plain "__"-separated relation paths
// ("comment_set", "tags", "author__profile", "books__read_by") or Prefetch
// values carrying a custom QuerySet and/or ToAttr cache key.
//
// Forward FK and O2O relations are stored directly on the field via SetObject
// (even on models without orm.RelCache). Reverse FK, reverse O2O, M2M (both
// sides), and custom ToAttr results are cached in orm.RelCache so subsequent
// RelatedManager, ManyManager, RelatedOne, and Prefetched calls execute no
// queries. Calling PrefetchRelated() with no arguments or PrefetchRelated(nil)
// clears previously configured prefetches, matching Django's
// prefetch_related(None).
func (qs *QuerySet[T]) PrefetchRelated(lookups ...any) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.withPrefetchRelated(lookups)}
}

// withPrefetchRelated returns a clone of q that prefetches lookups; see
// QuerySet.PrefetchRelated.
func (q *query) withPrefetchRelated(lookups []any) *query {
	cp := q.clone()
	if err := q.combinedErr("prefetch_related"); err != nil {
		cp.setErr(err)
		return cp
	}
	specs, reset, err := parsePrefetchLookups(lookups)
	if err != nil {
		cp.setErr(err)
		return cp
	}
	if reset {
		cp.prefetchRelated = nil
		return cp
	}
	for _, spec := range specs {
		if (pathNames{filtered: cp.filtered}).filteredRelation(prefetchRoot(spec)) != nil {
			cp.setErr(errors.New("orm: prefetch_related() is not supported with FilteredRelation"))
			return cp
		}
	}
	cp.prefetchRelated = append(cp.prefetchRelated, specs...)
	return cp
}

// prefetchRoot returns the first name of the path that spec stores its
// result under, Django's prefetch_to: the lookup with ToAttr in place of its
// last name.
func prefetchRoot(spec Prefetch) string {
	root, _, nested := strings.Cut(spec.Lookup, lookupSep)
	if !nested && spec.ToAttr != "" {
		return spec.ToAttr
	}
	return root
}

// Filter returns a clone restricted to the rows matching every condition. The
// arguments are alternating keys and values, conditions built with Q, or a mix
// of both:
//
//	Filter("name", "x")                       name = 'x'
//	Filter("age__gte", 18, "name__in", names) both conditions
//	Filter("author__name__icontains", "ada")  across a relation, with a JOIN
//	Filter(orm.Q("a", 1).Or(orm.Q("b", 2)))   a = 1 OR b = 2
//
// The lookups are exact (the default), iexact, gt, gte, lt, lte, contains,
// icontains, startswith, istartswith, endswith, iendswith, in, range, isnull,
// regex, and iregex. A nil value with exact means IS NULL. The value of a
// foreign key may be a primary key, an orm.FK[T], or a model instance. A value
// may also be an Expr, to compare with another column: Filter("a__gt",
// orm.F("b")).
func (qs *QuerySet[T]) Filter(args ...any) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.filter(args, false)}
}

// Exclude returns a clone without the rows matching the conditions, which take
// the same form as in Filter. Several conditions in one call are negated
// together: Exclude("a", 1, "b", 2) drops the rows where both hold, as
// Django's exclude(a=1, b=2) does. A row whose compared column is NULL is
// kept, also as in Django.
func (qs *QuerySet[T]) Exclude(args ...any) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.filter(args, true)}
}

// OrderBy returns a clone ordered by the given terms, after any ordering it
// already has. A term is a key or an expression. A leading "-" orders a key
// descending, a key may span relations ("author__name") or name an
// annotation, and "?" orders randomly. An Expr orders ascending, and an
// OrderExpr, which Expr.Asc and Expr.Desc return, in its direction:
//
//	OrderBy("-pub_date", orm.Lower("headline"), orm.F("author").Desc().NullsLast())
//
// Calling OrderBy without arguments clears the ordering. Any other argument
// type is an error when the queryset runs.
//
// Django's order_by replaces the previous ordering; OrderBy appends to it, so
// that orderings can be built up step by step.
func (qs *QuerySet[T]) OrderBy(terms ...any) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.orderByArgs(terms)}
}

// Ordering returns the terms the rows are ordered by, in the form OrderBy
// takes them: a key, "-" and a key, "?" or an OrderExpr. They are the terms of
// OrderBy, or the default ordering of the model when OrderBy was not called
// and no aggregate annotation groups the rows. It is empty for an unordered
// queryset.
func (qs *QuerySet[T]) Ordering() []any {
	return qs.q.ordering()
}

// ordering returns the terms of QuerySet.Ordering.
//
//go:noinline
func (q *query) ordering() []any {
	return orderArgs(q.effectiveOrders())
}

// ExplicitOrdering returns the terms of the OrderBy calls of qs, in the form
// of Ordering, Django's qs.query.order_by. Unlike Ordering, it leaves out
// the default ordering of the model: it is empty when OrderBy was not called
// or its last call cleared the ordering.
func (qs *QuerySet[T]) ExplicitOrdering() []any {
	return qs.q.explicitOrdering()
}

// explicitOrdering returns the terms of OrderBy of q; see
// QuerySet.ExplicitOrdering.
func (q *query) explicitOrdering() []any {
	if !q.explicitOrder {
		return []any{}
	}
	return orderArgs(q.orders)
}

// Ordered reports whether the rows come in a defined order, Django's
// qs.ordered: Ordering is not empty, or the queryset is one of None, which
// has no rows to order.
func (qs *QuerySet[T]) Ordered() bool {
	return qs.q.ordered()
}

// None returns a clone that matches no row, Django's none(). Reading it runs
// no statement: All returns no rows, Count zero, Exists false, Update and
// Delete change nothing, and Aggregate returns the value of each aggregate
// over no rows. Filters, ordering and the other builders apply to it as to
// any queryset, and it stays empty.
func (qs *QuerySet[T]) None() *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.setNone()}
}

// TotallyOrdered reports whether the ordering decides the position of every
// row, Django's totally_ordered: it names the primary key, a unique field that
// is not null, or every field of a unique_together set or of a unique
// constraint on fields without a condition, when none of them is nullable. An
// annotation that is F of a field of the model counts as that field. An
// ordering by a relation name, which orders by the related model, by a field
// of a related model or by an expression other than F does not count.
func (qs *QuerySet[T]) TotallyOrdered() bool {
	return qs.q.totallyOrdered()
}

// totallyOrdered implements QuerySet.TotallyOrdered.
func (q *query) totallyOrdered() bool {
	m := q.model
	if m == nil {
		return false
	}
	candidates := map[*Field]bool{}
	for _, t := range q.effectiveOrders() {
		if t.random {
			continue
		}
		key := t.key
		if t.expr != nil {
			if t.expr.kind != exprField {
				continue
			}
			key = t.expr.key
		}
		if a, ok := q.annotation(key); ok {
			if a.kind != exprField {
				continue
			}
			if f, ok := m.orderingField(a.key); ok {
				candidates[f] = true
			}
			continue
		}
		if key == "pk" {
			return true
		}
		f, ok := m.orderingField(key)
		// An ordering by a relation name orders by the related model.
		if !ok || (f.Rel != nil && key == f.Attr) {
			continue
		}
		candidates[f] = true
	}
	for f := range candidates {
		if (f.PrimaryKey || f.Unique) && !f.Null {
			return true
		}
	}
	sets := slices.Clone(m.uniqueTogether)
	for _, c := range m.constraints {
		if u, ok := c.(UniqueConstraint); ok && len(u.Fields) > 0 && u.Condition.empty() {
			sets = append(sets, u.Fields)
		}
	}
	for _, set := range sets {
		if len(set) > 0 && slices.IndexFunc(set, func(name string) bool {
			f, ok := m.byName[name]
			return !ok || !candidates[f] || f.Null
		}) < 0 {
			return true
		}
	}
	return false
}

// annotation returns the expression of the annotation name, the latest one
// when the name is annotated more than once.
func (q *query) annotation(name string) (Expr, bool) {
	for _, a := range slices.Backward(q.annotations) {
		if a.name == name {
			return a.expr, true
		}
	}
	return Expr{}, false
}

// orderingField returns the field of m that key names: "pk", an attribute
// name or a column name. A key that spans a relation names no field.
func (m *Model) orderingField(key string) (*Field, bool) {
	if key == "pk" {
		f := m.PrimaryKey()
		return f, f != nil
	}
	if f, ok := m.FieldByAttr(key); ok {
		return f, true
	}
	return m.FieldByColumn(key)
}

// Reverse returns a clone with the ordering reversed. A queryset without an
// ordering is ordered by descending primary key.
func (qs *QuerySet[T]) Reverse() *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.reversed()}
}

// Limit returns a clone capped to at most n rows, the end of Django's
// slice. A later Limit replaces an earlier one. A negative n is an error
// when the query runs, as Django refuses negative indexing.
func (qs *QuerySet[T]) Limit(n int) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.withLimit(n)}
}

// Offset returns a clone that skips the first n rows, the start of
// Django's slice. A later Offset replaces an earlier one. A negative n is an
// error when the query runs, as Django refuses negative indexing.
func (qs *QuerySet[T]) Offset(n int) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.withOffset(n)}
}

// Distinct returns a clone that removes duplicate rows (SELECT DISTINCT).
//
// With fields, it keeps one row for each value of them instead (SELECT
// DISTINCT ON), as Django's distinct(*fields). A field is a key, which can
// span relations and end in transforms, or the name of an annotation. The
// first terms of OrderBy must be the same fields, and they decide which row
// of each value is kept. Only PostgreSQL has DISTINCT ON. Distinct without
// fields removes the fields of an earlier call.
//
//	// The newest entry of each blog.
//	orm.Query[Entry](db).Distinct("blog").OrderBy("blog", "-pub_date")
func (qs *QuerySet[T]) Distinct(fields ...string) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.withDistinct(fields)}
}

// SelectForUpdate returns a clone whose rows are locked until the end of the
// transaction (SELECT ... FOR UPDATE), as Django's select_for_update. The
// options NoWait, SkipLocked, NoKey and LockOf change the lock; a later call
// replaces the options of an earlier one.
//
// On a dialect with row locks, such as PostgreSQL, a query of rows or values
// that locks runs inside Atomic only: outside it returns an error matched by
// ErrTransactionManagement. A dialect without row locks, such as SQLite,
// ignores SelectForUpdate. Count, Exists and Aggregate lock nothing. In the
// value of an "in" lookup the subquery keeps its lock and its ordering, which
// decides the order in which the rows are locked.
//
//	err := db.Atomic(ctx, func(ctx context.Context) error {
//		entries, err := orm.Query[Entry](db).Filter("author", author).
//			SelectForUpdate(orm.SkipLocked()).All(ctx)
//		...
//	})
func (qs *QuerySet[T]) SelectForUpdate(opts ...LockOption) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.selectForUpdate(opts)}
}

// selectForUpdate returns a clone of q that locks its rows; see
// QuerySet.SelectForUpdate.
func (q *query) selectForUpdate(opts []LockOption) *query {
	cp := q.forWrite().clone()
	cp.forUpdate = true
	cp.lock = lockConfig{}
	for _, opt := range opts {
		opt(&cp.lock)
	}
	if cp.lock.noWait && cp.lock.skipLocked {
		cp.setErr(errors.New("orm: the nowait option cannot be used with skip_locked.")) //nolint:revive,staticcheck // Django's message
	}
	return cp
}

// Annotate returns a clone with named expressions added to every row. The
// arguments are alternating names and expressions; an aggregate over a plain
// field may be passed without a name and is then named "<key>__<function>":
//
//	Annotate("n", orm.Count("id"))
//	Annotate(orm.Max("age"))               named "age__max"
//	Annotate("total", orm.F("a").Add(orm.F("b")))
//
// A condition is a boolean value: a Cond or a lookup expression, such as
// Annotate("recent", orm.Q("year__gte", 2000)) or Annotate("recent",
// orm.GreaterThanOrEqual("year", 2000)).
//
// An annotation can be used as a key in Filter, Exclude, OrderBy, Values, and
// ValuesList. An aggregate annotation groups the rows: by the row itself, or
// by the Values keys when Values was called first, which is Django's
// values().annotate() idiom for GROUP BY:
//
//	Query[Book](db).Values("author").Annotate("n", orm.Count("id"))
//
// Annotating a name again replaces the earlier annotation in its place, and
// the new expression reads the earlier value by that name:
//
//	Annotate("later", orm.F("start").Add(time.Hour)).
//		Annotate("later", orm.F("later").Add(time.Minute))
//
// The model struct has no place for an annotation value; read it with Values,
// ValuesList, or AllAnnotated.
func (qs *QuerySet[T]) Annotate(args ...any) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.annotate(args)}
}

// Alias returns a clone with named expressions that later calls can use but
// the rows do not select, Django's alias(). It takes the arguments of
// Annotate. Filter, Exclude, OrderBy, Update, Dates, DateTimes and later
// annotations read an alias by its name:
//
//	Alias("other_rating", orm.F("rating")).Filter("other_rating", 4.5)
//
// An alias is not computed for the rows, so Values, ValuesList and
// Aggregate refuse its name: annotate the name again to select it.
func (qs *QuerySet[T]) Alias(args ...any) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.alias(args)}
}

// Values returns a queryset of rows as maps from key to value instead of
// model structs. Without keys every field of the model is included, under its
// attribute name, or "<attribute>_id" for a foreign key, followed by the
// annotations. A key may span relations ("author__name") or name an
// annotation; the map uses the key as it was given.
func (qs *QuerySet[T]) Values(keys ...string) *ValuesQuerySet {
	return &ValuesQuerySet{q: qs.q.withValues(keys)}
}

// ValuesList returns a queryset of rows as slices of values, in the order of
// fields, instead of model structs, Django's values_list(). A field is a key
// of Values or an expression (an Expr or a Cond), which is selected without
// a separate Annotate:
//
//	orm.Query[Company](db).ValuesList("name", orm.F("ceo__salary"))
//
// An expression is annotated under the name that Django gives it: its
// default alias or the name of its kind, followed by a counter, such as
// "id__count1" for orm.Count("id") or "f1" for an F.
func (qs *QuerySet[T]) ValuesList(fields ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: qs.q.withValuesList(fields)}
}
