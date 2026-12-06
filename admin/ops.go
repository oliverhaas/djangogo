package admin

import (
	"context"
	"fmt"
	"net/url"
	"reflect"
	"time"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// querySpec describes a type-independent changelist or action query executed
// through modelOps closures.
type querySpec struct {
	// base is the queryset that the query starts from, a *orm.QuerySet of
	// the model from ModelAdmin.GetQueryset; nil starts from the default
	// manager.
	base          orm.AnyQuerySet
	filters       []orm.Cond
	ordering      []any
	selectRelated []string
	// prefetchRelated are forward relations loaded in one query each.
	prefetchRelated []string
	distinct        bool
	limit           int // <= 0 means unlimited (unless limitZero is true)
	limitZero       bool
	offset          int
}

// applySpec translates spec onto a typed *orm.QuerySet[T].
func applySpec[T any](qs *orm.QuerySet[T], spec querySpec) *orm.QuerySet[T] {
	for _, f := range spec.filters {
		qs = qs.Filter(f)
	}
	if len(spec.selectRelated) > 0 {
		qs = qs.SelectRelated(spec.selectRelated...)
	}
	for _, p := range spec.prefetchRelated {
		qs = qs.PrefetchRelated(p)
	}
	if len(spec.ordering) > 0 {
		// The ordering replaces that of the base, as Django's order_by does.
		qs = qs.OrderBy().OrderBy(spec.ordering...)
	}
	if spec.distinct {
		qs = qs.Distinct()
	}
	if spec.offset > 0 {
		qs = qs.Offset(spec.offset)
	}
	if spec.limitZero {
		qs = qs.Limit(0)
	} else if spec.limit > 0 {
		qs = qs.Limit(spec.limit)
	}
	return qs
}

// modelOps is the type-erased set of CRUD and query operations for one
// registered model. Register[T] builds these closures over the generic ORM so
// that views and the site can manipulate rows without knowing the concrete
// model type. Every closure works with any values that are concretely *T.
type modelOps struct {
	// newPtr returns a fresh *T as an any.
	newPtr func() any
	// totallyOrdered reports whether ordering decides the position of every
	// row, orm.QuerySet.TotallyOrdered. An empty ordering does not.
	totallyOrdered func(ordering []any) bool
	// all returns every row of the default manager, ordered by the given
	// OrderBy terms, as a []any whose elements are *T pointing into a stable
	// backing slice.
	all func(ctx context.Context, ordering []string) ([]any, error)
	// query executes spec and returns matching rows as []any of *T.
	query func(ctx context.Context, spec querySpec) ([]any, error)
	// count executes COUNT(*) for spec (ignoring limit/offset/ordering).
	count func(ctx context.Context, spec querySpec) (int64, error)
	// pks returns the primary keys of rows matching spec.
	pks func(ctx context.Context, spec querySpec) ([]any, error)
	// distinctValues returns the distinct values of key matching spec, ordered by key.
	distinctValues func(ctx context.Context, spec querySpec, key string) ([]any, error)
	// deleteSpec deletes all rows matching spec and returns the deleted count.
	deleteSpec func(ctx context.Context, spec querySpec) (int64, error)
	// dateRange returns the earliest and the latest value of the date or
	// datetime field key of the rows matching spec, zero times when no row
	// has one.
	dateRange func(ctx context.Context, spec querySpec, key string) (first, last time.Time, err error)
	// dates returns the distinct values of the date or datetime field key of
	// the rows matching spec, truncated to kind, ascending: orm.QuerySet.Dates,
	// or DateTimes when datetimes is set.
	dates func(ctx context.Context, spec querySpec, key, kind string, datetimes bool) ([]time.Time, error)
	// facetCounts counts, for each facet, the rows matching spec that match
	// the facet, by facet key, in one query: Django's get_facet_queryset.
	facetCounts func(ctx context.Context, spec querySpec, facets []facet) (map[string]int64, error)
	// get returns the row of spec with the given primary key as a *T, or
	// orm.ErrDoesNotExist when no such row exists.
	get func(ctx context.Context, spec querySpec, pk any) (any, error)
	// querySet returns the queryset of spec, for
	// ModelAdmin.GetChangelistQueryset.
	querySet func(spec querySpec) orm.AnyQuerySet
	// rootOrdering returns the OrderBy terms of the queryset that base, a
	// result of ModelAdmin.GetQueryset, starts from, or of the default
	// manager when base is nil: orm.QuerySet.ExplicitOrdering. It fails
	// when base is not a *orm.QuerySet of the model.
	rootOrdering func(base orm.AnyQuerySet) ([]any, error)
	// create inserts obj (a *T) as a new row, writing back the assigned PK.
	create func(ctx context.Context, obj any) error
	// update saves obj, the row loaded with the given primary key.
	update func(ctx context.Context, pk any, obj any) error
	// del removes obj, the row with the given primary key, with obj as the
	// origin of the delete signals.
	del func(ctx context.Context, obj, pk any) error
	// changelistSet returns the formset of the list_editable fields with
	// opts and no extra form, Django's get_changelist_formset: over rows,
	// which the changelist has loaded, when spec is nil, else over the rows
	// that spec selects.
	changelistSet func(opts []forms.ModelFormOption, rows []any, spec *querySpec) changelistSet
}

// buildOps constructs the type-erased modelOps for model T against db, capturing
// m so update can build column assignments from the model's non-auto fields.
func buildOps[T any](db *orm.DB, m *orm.Model) modelOps {
	// start returns the queryset of spec, which starts from spec.base, else
	// from the default manager.
	start := func(spec querySpec) *orm.QuerySet[T] {
		if base, ok := spec.base.(*orm.QuerySet[T]); ok && base != nil {
			return applySpec(base, spec)
		}
		return applySpec(orm.DefaultQuery[T](db), spec)
	}
	return modelOps{
		newPtr: func() any { return new(T) },

		totallyOrdered: func(ordering []any) bool {
			return len(ordering) > 0 && orm.Query[T](db).OrderBy(ordering...).TotallyOrdered()
		},

		all: func(ctx context.Context, ordering []string) ([]any, error) {
			qs := orm.DefaultQuery[T](db)
			for _, o := range ordering {
				qs = qs.OrderBy(o)
			}
			rows, err := qs.All(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]any, len(rows))
			for i := range rows {
				// Address into the slice; element addresses are stable for
				// the lifetime of the returned slice so reflection on each
				// *T reads the right struct.
				out[i] = &rows[i]
			}
			return out, nil
		},

		query: func(ctx context.Context, spec querySpec) ([]any, error) {
			qs := start(spec)
			rows, err := qs.All(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]any, len(rows))
			for i := range rows {
				out[i] = &rows[i]
			}
			return out, nil
		},

		count: func(ctx context.Context, spec querySpec) (int64, error) {
			countSpec := querySpec{
				base:     spec.base,
				filters:  spec.filters,
				distinct: spec.distinct,
			}
			return start(countSpec).Count(ctx)
		},

		pks: func(ctx context.Context, spec querySpec) ([]any, error) {
			pkSpec := querySpec{
				base:     spec.base,
				filters:  spec.filters,
				ordering: spec.ordering,
				distinct: spec.distinct,
			}
			return start(pkSpec).ValuesList("pk").Flat(ctx)
		},

		distinctValues: func(ctx context.Context, spec querySpec, key string) ([]any, error) {
			valSpec := querySpec{
				base:    spec.base,
				filters: spec.filters,
			}
			return start(valSpec).ValuesList(key).Distinct().OrderBy(key).Flat(ctx)
		},

		deleteSpec: func(ctx context.Context, spec querySpec) (int64, error) {
			delSpec := querySpec{
				base:     spec.base,
				filters:  spec.filters,
				distinct: spec.distinct,
			}
			return start(delSpec).Delete(ctx)
		},

		dateRange: func(ctx context.Context, spec querySpec, key string) (time.Time, time.Time, error) {
			res, err := start(querySpec{base: spec.base, filters: spec.filters}).
				Aggregate(ctx, "first", orm.Min(key), "last", orm.Max(key))
			if err != nil {
				return time.Time{}, time.Time{}, err
			}
			return aggregateTime(res["first"]), aggregateTime(res["last"]), nil
		},

		dates: func(ctx context.Context, spec querySpec, key, kind string, datetimes bool) ([]time.Time, error) {
			qs := start(querySpec{base: spec.base, filters: spec.filters})
			if datetimes {
				return qs.DateTimes(ctx, key, kind, "ASC")
			}
			dates, err := qs.Dates(ctx, key, kind, "ASC")
			if err != nil {
				return nil, err
			}
			out := make([]time.Time, len(dates))
			for i, d := range dates {
				out[i] = d.Time()
			}
			return out, nil
		},

		facetCounts: func(ctx context.Context, spec querySpec, facets []facet) (map[string]int64, error) {
			out := make(map[string]int64, len(facets))
			if len(facets) == 0 {
				return out, nil
			}
			qs := start(querySpec{base: spec.base, filters: spec.filters, distinct: spec.distinct})
			args := make([]any, 0, 2*len(facets))
			for _, f := range facets {
				cond := f.cond
				if f.subquery {
					cond = orm.Q("pk__in", qs.Filter(f.cond).ValuesList("pk"))
				}
				args = append(args, f.key, orm.Count("pk").Filter(cond))
			}
			res, err := qs.Aggregate(ctx, args...)
			if err != nil {
				return nil, err
			}
			for k, v := range res {
				out[k], _ = v.(int64)
			}
			return out, nil
		},

		get: func(ctx context.Context, spec querySpec, pk any) (any, error) {
			v, err := start(spec).Get(ctx, "pk", pk)
			if err != nil {
				return nil, err
			}
			return &v, nil
		},

		querySet: func(spec querySpec) orm.AnyQuerySet { return start(spec) },

		rootOrdering: func(base orm.AnyQuerySet) ([]any, error) {
			switch qs := base.(type) {
			case nil:
				return orm.DefaultQuery[T](db).ExplicitOrdering(), nil
			case *orm.QuerySet[T]:
				if qs == nil {
					return orm.DefaultQuery[T](db).ExplicitOrdering(), nil
				}
				return qs.ExplicitOrdering(), nil
			}
			return nil, fmt.Errorf("admin: GetQueryset of %s returned a %T, not a *orm.QuerySet[%s]",
				m.Label(), base, reflect.TypeFor[T]().Name())
		},

		create: func(ctx context.Context, obj any) error {
			return orm.Query[T](db).Create(ctx, obj.(*T))
		},

		update: func(ctx context.Context, pk any, obj any) error {
			// Django's ModelAdmin.save_model calls obj.save(): auto_now
			// fields are stamped and the save signals fire. A form cannot
			// change an autoincrement key; an editable key that the form
			// changed saves as a new row, as in Django.
			if pkField := m.PrimaryKey(); pkField != nil && pkField.Kind == orm.KindAuto {
				if id, ok := pk.(int64); ok {
					if f := reflect.ValueOf(obj).Elem().FieldByIndex(pkField.Index); f.CanInt() {
						f.SetInt(id)
					}
				}
			}
			return orm.Query[T](db).Save(ctx, obj.(*T))
		},

		del: func(ctx context.Context, obj, pk any) error {
			_, err := orm.Query[T](db).Filter("pk", pk).Delete(ctx, orm.WithOrigin(obj))
			return err
		},

		changelistSet: func(opts []forms.ModelFormOption, rows []any, spec *querySpec) changelistSet {
			fs := forms.NewModelFormSet[T](db, opts...)
			fs.Extra = 0
			if spec != nil {
				fs.QuerySet = start(*spec)
			} else {
				fs.Objects = make([]*T, len(rows))
				for i, row := range rows {
					fs.Objects[i] = row.(*T)
				}
			}
			return &typedChangelistSet[T]{fs: fs}
		},
	}
}

// changelistSet is the type-independent view of the forms.ModelFormSet of a
// changelist with list_editable.
type changelistSet interface {
	// base returns the formset.
	base() *forms.FormSet
	// bind binds the formset to data and the uploaded files.
	bind(data url.Values, uploaded files.UploadedFiles)
	// instances returns the instance of each form, aligned with Forms.
	instances() []any
	// adding reports, aligned with Forms, whether saving the form creates
	// a row.
	adding() []bool
}

// typedChangelistSet is the changelistSet of a ModelFormSet of T.
type typedChangelistSet[T any] struct {
	fs *forms.ModelFormSet[T]
}

// base returns the formset.
func (t *typedChangelistSet[T]) base() *forms.FormSet { return t.fs.FormSet }

// bind binds the formset to data and the uploaded files.
func (t *typedChangelistSet[T]) bind(data url.Values, uploaded files.UploadedFiles) {
	t.fs = t.fs.BindFiles(data, uploaded)
}

// instances returns the instance of each form, aligned with Forms.
func (t *typedChangelistSet[T]) instances() []any {
	mfs := t.fs.ModelForms()
	out := make([]any, len(mfs))
	for i, mf := range mfs {
		out[i] = mf.Instance()
	}
	return out
}

// adding reports, aligned with Forms, whether saving the form creates a row.
func (t *typedChangelistSet[T]) adding() []bool {
	mfs := t.fs.ModelForms()
	out := make([]bool, len(mfs))
	for i, mf := range mfs {
		out[i] = mf.Adding()
	}
	return out
}

// aggregateTime returns the time of a Min or Max of a date (an orm.Date) or a
// datetime field, the zero time for NULL.
func aggregateTime(v any) time.Time {
	switch v := v.(type) {
	case time.Time:
		return v
	case orm.Date:
		return v.Time()
	}
	return time.Time{}
}
