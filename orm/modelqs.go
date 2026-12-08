package orm

import (
	"context"
	"fmt"
	"reflect"
	"time"
)

// ModelQuerySet is a queryset for a model known only at run time, such as the
// model that a fixture names. Its rows are pointers to new instances of the
// model. Like a QuerySet it is lazy, and each chain method returns a clone.
type ModelQuerySet struct {
	q *query
}

// QueryModel starts a ModelQuerySet of every row of the model m, in the
// default ordering of m. It is Query[T](db) for code that knows the model only
// at run time.
func QueryModel(db *DB, m *Model) *ModelQuerySet {
	q := newQuery(db, m)
	if m == nil {
		q.setErr(fmt.Errorf("orm: QueryModel needs a model"))
	}
	return &ModelQuerySet{q: q}
}

// RelatedMany returns a ModelQuerySet of the targets related to owner, a
// pointer to an instance of a model, through the forward many-to-many field f
// of that model, in the default ordering of the target model. It is the
// queryset of Many for code that knows the target model only at run time, and
// like it reads the rows of the default manager of the target model.
func RelatedMany(db *DB, owner any, f *Field) (*ModelQuerySet, error) {
	if f == nil || f.Rel == nil || f.Rel.Kind != RelM2M {
		return nil, fmt.Errorf("orm: RelatedMany needs a many-to-many field")
	}
	core, err := newDynamicManyManager(db, owner, f)
	if err != nil {
		return nil, err
	}
	return &ModelQuerySet{q: core.ownerRows()}, nil
}

// AsModelQuerySet returns the rows of qs, a *QuerySet of a model or a
// *ModelQuerySet, as a ModelQuerySet. It returns false for a nil queryset
// and for a queryset of other rows, such as the result of Values.
func AsModelQuerySet(qs AnyQuerySet) (*ModelQuerySet, bool) {
	rows, ok := qs.(interface{ modelQuery() *query })
	if !ok {
		return nil, false
	}
	q := rows.modelQuery()
	if q == nil {
		return nil, false
	}
	return &ModelQuerySet{q: q}, true
}

// AsQuerySet returns the rows of qs, a *QuerySet or a *ModelQuerySet of the
// model whose Go type is T, as a QuerySet of T. It returns false for a nil
// queryset, a queryset of other rows, and a queryset of another model.
func AsQuerySet[T any](qs AnyQuerySet) (*QuerySet[T], bool) {
	mqs, ok := AsModelQuerySet(qs)
	if !ok || mqs.q.model == nil || mqs.q.model.goType != reflect.TypeFor[T]() {
		return nil, false
	}
	return &QuerySet[T]{q: mqs.q}, true
}

// subquery exposes the query, so that a ModelQuerySet can be the value of
// Subquery, Exists and an "in" lookup.
func (qs *ModelQuerySet) subquery() *query { return qs.q }

// modelQuery returns the query of qs for AsModelQuerySet, nil for a nil qs.
func (qs *ModelQuerySet) modelQuery() *query {
	if qs == nil {
		return nil
	}
	return qs.q
}

// DB returns the handle the queryset runs on; see QuerySet.DB.
func (qs *ModelQuerySet) DB() *DB { return qs.q.db }

// Model returns the model of the rows.
func (qs *ModelQuerySet) Model() *Model { return qs.q.model }

// Filter returns a clone restricted to the rows matching the conditions; see
// QuerySet.Filter.
func (qs *ModelQuerySet) Filter(args ...any) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.filter(args, false)}
}

// Exclude returns a clone without the rows matching the conditions; see
// QuerySet.Exclude.
func (qs *ModelQuerySet) Exclude(args ...any) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.filter(args, true)}
}

// None returns a clone that matches no row, Django's none(); see
// QuerySet.None.
func (qs *ModelQuerySet) None() *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.setNone()}
}

// OrderBy returns a clone ordered by the given terms; see QuerySet.OrderBy.
func (qs *ModelQuerySet) OrderBy(terms ...any) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.orderByArgs(terms)}
}

// SelectRelated returns a clone that loads the named relations in the same
// query; see QuerySet.SelectRelated.
func (qs *ModelQuerySet) SelectRelated(fields ...string) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.withSelectRelated(fields)}
}

// PrefetchRelated returns a clone that loads the named relations with one
// query per level; see QuerySet.PrefetchRelated.
func (qs *ModelQuerySet) PrefetchRelated(lookups ...any) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.withPrefetchRelated(lookups)}
}

// Ordering returns the terms that order the rows; see QuerySet.Ordering.
func (qs *ModelQuerySet) Ordering() []any { return orderArgs(qs.q.effectiveOrders()) }

// ExplicitOrdering returns the terms of OrderBy; see
// QuerySet.ExplicitOrdering.
func (qs *ModelQuerySet) ExplicitOrdering() []any { return qs.q.explicitOrdering() }

// Ordered reports whether the rows are ordered; see QuerySet.Ordered.
func (qs *ModelQuerySet) Ordered() bool { return qs.q.ordered() }

// TotallyOrdered reports whether the ordering decides the position of every
// row; see QuerySet.TotallyOrdered.
func (qs *ModelQuerySet) TotallyOrdered() bool { return qs.q.totallyOrdered() }

// Reverse returns a clone in the reverse ordering; see QuerySet.Reverse.
func (qs *ModelQuerySet) Reverse() *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.reversed()}
}

// Limit returns a clone that reads at most n rows; see QuerySet.Limit.
func (qs *ModelQuerySet) Limit(n int) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.withLimit(n)}
}

// Offset returns a clone that skips the first n rows; see QuerySet.Offset.
func (qs *ModelQuerySet) Offset(n int) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.withOffset(n)}
}

// Distinct returns a clone without repeated rows; see QuerySet.Distinct.
func (qs *ModelQuerySet) Distinct(fields ...string) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.withDistinct(fields)}
}

// Annotate returns a clone with the annotations; see QuerySet.Annotate.
func (qs *ModelQuerySet) Annotate(args ...any) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.annotate(args)}
}

// Values returns the rows as maps of the keys; see QuerySet.Values.
func (qs *ModelQuerySet) Values(keys ...string) *ValuesQuerySet {
	return &ValuesQuerySet{q: qs.q.withValues(keys)}
}

// ValuesList returns the rows as lists of the values of fields; see
// QuerySet.ValuesList.
func (qs *ModelQuerySet) ValuesList(fields ...any) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: qs.q.withValuesList(fields)}
}

// Only returns a clone that loads the primary key and the named fields only;
// see QuerySet.Only.
func (qs *ModelQuerySet) Only(keys ...string) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.onlyFields(keys)}
}

// All runs the query and returns every matching row as a pointer to a new
// instance of the model, with the relations of SelectRelated and
// PrefetchRelated loaded.
func (qs *ModelQuerySet) All(ctx context.Context) ([]any, error) {
	if qs.q.err != nil {
		return nil, qs.q.err
	}
	var out []any
	var elems []reflect.Value
	err := qs.q.fetch(ctx, func(row reflect.Value, _ *rowPlan, _ []any) {
		out = append(out, row.Addr().Interface())
		elems = append(elems, row)
	})
	if err != nil {
		return nil, err
	}
	if len(elems) > 0 && len(qs.q.prefetchRelated) > 0 {
		if err := prefetchRelatedObjects(ctx, qs.q.db, qs.q.model, elems, qs.q.prefetchRelated); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get returns the single row that matches the conditions, as a pointer to a
// new instance of the model. It returns ErrDoesNotExist when no row matches
// and ErrMultipleObjectsReturned when several do; see QuerySet.Get.
func (qs *ModelQuerySet) Get(ctx context.Context, args ...any) (any, error) {
	matching, limit := qs.q.getQuery(args)
	rows, err := (&ModelQuerySet{q: matching}).All(ctx)
	if err != nil {
		return nil, err
	}
	return singleRow(qs.q.model, rows, limit)
}

// Count returns the number of matching rows.
func (qs *ModelQuerySet) Count(ctx context.Context) (int64, error) {
	if qs.q.err != nil {
		return 0, qs.q.err
	}
	return qs.q.count(ctx)
}

// Delete deletes the matching rows and returns their number; see
// QuerySet.Delete.
func (qs *ModelQuerySet) Delete(ctx context.Context, opts ...DeleteOption) (int64, error) {
	return qs.q.deleteMatching(ctx, qs, opts)
}

// Aggregate computes aggregates over the matching rows; see
// QuerySet.Aggregate.
func (qs *ModelQuerySet) Aggregate(ctx context.Context, args ...any) (map[string]any, error) {
	return qs.q.runAggregate(ctx, args)
}

// Dates returns the distinct values of a date or datetime field, truncated to
// kind; see QuerySet.Dates.
func (qs *ModelQuerySet) Dates(ctx context.Context, field, kind, order string) ([]Date, error) {
	return qs.q.dates(ctx, field, kind, order)
}

// DateTimes returns the distinct values of a datetime field, truncated to
// kind; see QuerySet.DateTimes.
func (qs *ModelQuerySet) DateTimes(ctx context.Context, field, kind, order string) ([]time.Time, error) {
	return qs.q.dateTimes(ctx, field, kind, order)
}

// Update sets the assignments on every matching row and returns the number
// of rows changed; see QuerySet.Update.
func (qs *ModelQuerySet) Update(ctx context.Context, assignments ...any) (int64, error) {
	return qs.q.forWrite().update(ctx, assignments)
}

// Create inserts obj, a pointer to an instance of the model, as a new row;
// see QuerySet.Create.
func (qs *ModelQuerySet) Create(ctx context.Context, obj any, opts ...SaveOption) error {
	if err := qs.checkInstance(obj, "Create"); err != nil {
		return err
	}
	return qs.q.create(ctx, obj, opts)
}

// Save writes obj, a pointer to an instance of the model, to the database;
// see QuerySet.Save.
func (qs *ModelQuerySet) Save(ctx context.Context, obj any, opts ...SaveOption) error {
	if err := qs.checkInstance(obj, "Save"); err != nil {
		return err
	}
	return qs.q.save(ctx, obj, opts)
}

// checkInstance returns an error when obj is not a pointer to an instance of
// the model of qs or the queryset has an error.
func (qs *ModelQuerySet) checkInstance(obj any, op string) error {
	if qs.q.err != nil {
		return qs.q.err
	}
	rv := reflect.ValueOf(obj)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Type() != qs.q.model.goType {
		return fmt.Errorf("orm: %s of %s needs a pointer to an instance of the model, got %T",
			op, qs.q.model.Name(), obj)
	}
	return nil
}
