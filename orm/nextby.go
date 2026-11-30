package orm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
)

// errNextUnsaved is the error of GetNextBy and GetPreviousBy for an object
// without a primary key, Django's ValueError.
var errNextUnsaved = errors.New("orm: get_next/get_previous cannot be used on unsaved objects")

// GetNextBy returns the object of T that follows obj in the order of the
// date or datetime field named field, Django's obj.get_next_by_FOO(**kwargs).
// Rows with the same value follow in the order of the primary key, so that
// no row is skipped or returned twice. filters restrict the rows as the
// arguments of Filter do, and the rows come from the default manager of T.
// The error matches ErrDoesNotExist when no row follows obj.
//
// The field must be a date or datetime field that is not null, as Django
// adds the method only for those, and obj must have a primary key.
func GetNextBy[T any](ctx context.Context, db *DB, obj *T, field string, filters ...any) (T, error) {
	return getNextOrPreviousBy(ctx, db, obj, field, true, filters)
}

// GetPreviousBy returns the object of T that precedes obj in the order of
// the date or datetime field named field, Django's
// obj.get_previous_by_FOO(**kwargs); see GetNextBy.
func GetPreviousBy[T any](ctx context.Context, db *DB, obj *T, field string, filters ...any) (T, error) {
	return getNextOrPreviousBy(ctx, db, obj, field, false, filters)
}

// getNextOrPreviousBy implements GetNextBy, or GetPreviousBy when isNext is
// false, as Django's Model._get_next_or_previous_by_FIELD.
func getNextOrPreviousBy[T any](ctx context.Context, db *DB, obj *T, field string, isNext bool,
	filters []any,
) (T, error) {
	var zero T
	qs := DefaultQuery[T](db)
	if qs.q.err != nil {
		return zero, qs.q.err
	}
	m := qs.q.model
	f, ok := lookupField(m, field)
	if !ok || (f.Kind != KindDate && f.Kind != KindDateTime) || f.Null || f.Index == nil {
		return zero, fmt.Errorf("orm: GetNextBy and GetPreviousBy need a date or datetime field "+
			"that is not null, not %s.%s", m.name, field)
	}
	pk, ok := m.PKOf(obj)
	if !ok {
		return zero, errNextUnsaved
	}
	value := reflect.ValueOf(obj).Elem().FieldByIndex(f.Index).Interface()
	op, order := "gt", ""
	if !isNext {
		op, order = "lt", "-"
	}
	cond := Q(f.Attr, value, "pk__"+op, pk).Or(Q(f.Attr+"__"+op, value))
	next := qs.Filter(filters...).Filter(cond).OrderBy().OrderBy(order+f.Attr, order+"pk")
	return first[T](ctx, next.q)
}
