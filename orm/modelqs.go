package orm

import (
	"context"
	"fmt"
	"reflect"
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

// subquery exposes the query, so that a ModelQuerySet can be the value of
// Subquery, Exists and an "in" lookup.
func (qs *ModelQuerySet) subquery() *query { return qs.q }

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

// Only returns a clone that loads the primary key and the named fields only;
// see QuerySet.Only.
func (qs *ModelQuerySet) Only(keys ...string) *ModelQuerySet {
	return &ModelQuerySet{q: qs.q.onlyFields(keys)}
}

// All runs the query and returns every matching row as a pointer to a new
// instance of the model.
func (qs *ModelQuerySet) All(ctx context.Context) ([]any, error) {
	if qs.q.err != nil {
		return nil, qs.q.err
	}
	var out []any
	err := qs.q.fetch(ctx, func(row reflect.Value, _ *rowPlan, _ []any) {
		out = append(out, row.Addr().Interface())
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Get returns the single row that matches the conditions, as a pointer to a
// new instance of the model. It returns ErrDoesNotExist when no row matches
// and ErrMultipleObjectsReturned when several do; see QuerySet.Get.
func (qs *ModelQuerySet) Get(ctx context.Context, args ...any) (any, error) {
	q := qs.q.filter(args, false).orderByArgs(nil)
	q.limit = maxGetResults
	rows, err := (&ModelQuerySet{q: q}).All(ctx)
	if err != nil {
		return nil, err
	}
	switch len(rows) {
	case 0:
		return nil, doesNotExist(qs.q.model)
	case 1:
		return rows[0], nil
	default:
		return nil, multipleObjects(qs.q.model, len(rows), maxGetResults)
	}
}

// Count returns the number of matching rows.
func (qs *ModelQuerySet) Count(ctx context.Context) (int64, error) {
	if qs.q.err != nil {
		return 0, qs.q.err
	}
	return qs.q.count(ctx)
}

// Update sets the assignments on every matching row and returns the number
// of rows changed; see QuerySet.Update.
func (qs *ModelQuerySet) Update(ctx context.Context, assignments ...any) (int64, error) {
	return qs.q.forWrite().update(ctx, assignments)
}

// Create inserts obj, a pointer to an instance of the model, as a new row;
// see QuerySet.Create.
func (qs *ModelQuerySet) Create(ctx context.Context, obj any) error {
	v, err := qs.instance(obj, "Create")
	if err != nil {
		return err
	}
	q := qs.q.forWrite()
	if q.err != nil {
		return q.err
	}
	return createObject(ctx, q.db, q.model, v)
}

// Save writes obj, a pointer to an instance of the model, to the database;
// see QuerySet.Save.
func (qs *ModelQuerySet) Save(ctx context.Context, obj any, opts ...SaveOption) error {
	v, err := qs.instance(obj, "Save")
	if err != nil {
		return err
	}
	q := qs.q.forWrite()
	if q.err != nil {
		return q.err
	}
	return saveObject(ctx, q.db, q.model, v, opts)
}

// instance returns the struct that obj points to, or an error when obj is not
// a pointer to an instance of the model of qs or the queryset has an error.
func (qs *ModelQuerySet) instance(obj any, op string) (reflect.Value, error) {
	if qs.q.err != nil {
		return reflect.Value{}, qs.q.err
	}
	rv := reflect.ValueOf(obj)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Type() != qs.q.model.goType {
		return reflect.Value{}, fmt.Errorf("orm: %s of %s needs a pointer to an instance of the model, got %T",
			op, qs.q.model.Name(), obj)
	}
	return rv.Elem(), nil
}
