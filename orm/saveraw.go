package orm

import (
	"context"
	"fmt"
	"reflect"
)

// rawKey is the context key under which SaveRaw marks its signals as raw.
type rawKey struct{}

// IsRaw reports, inside a PreSave or PostSave handler, whether the save stores
// the object exactly as given, like the raw argument of Django's pre_save and
// post_save signals. Loading a fixture saves raw: a handler that reads or
// changes other rows returns early when IsRaw is true, because those rows can
// still be missing.
func IsRaw(ctx context.Context) bool {
	raw, _ := ctx.Value(rawKey{}).(bool)
	return raw
}

// SaveRaw writes obj, a pointer to an instance of a model of db, exactly as it
// is, like Django's save_base(raw=True) that loaddata and the objects of the
// serializers use. Defaults are not applied, auto_now fields are not stamped
// and related objects are not checked. An object with a primary key updates
// the row with that key, or is inserted when no such row exists. An object
// without a primary key is inserted, and the key that the database assigns is
// written back. A primary key that is neither an auto field nor a relation is
// always set, so a key of 0, false or "" updates its row.
// PreSave and PostSave handlers run with IsRaw true, and Created tells a
// PostSave handler whether the row was inserted.
func SaveRaw(ctx context.Context, db *DB, obj any) error {
	m, ok := db.Registry().ModelOf(obj)
	rv := reflect.ValueOf(obj)
	if !ok || rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("orm: SaveRaw needs a pointer to a model instance, got %T", obj)
	}
	if err := swappedError(m); err != nil {
		return err
	}
	db, err := db.route(m, true, Hints{"instance": obj})
	if err != nil {
		return err
	}
	v := rv.Elem()
	ctx = context.WithValue(withUsing(ctx, db), rawKey{}, true)
	if err := fireModelSignal(ctx, m.goType, preSave, []reflect.Value{v}); err != nil {
		return err
	}
	// A raw save writes the table of the model only, as in Django: the rows
	// of the parents of a multi-table inherited model are objects of their
	// own in a fixture.
	pk := m.PrimaryKey()
	own := m.ownPart()
	updated := false
	if pk != nil && (!pkFieldIsZero(pk, v.FieldByIndex(pk.Index)) || rawPKAlwaysSet(pk)) {
		var err error
		updated, err = db.updatePart(ctx, m, own, v, own.nonKey(), false, nil)
		if err != nil {
			db.markForRollbackOnError(ctx, err)
			return err
		}
	}
	if !updated {
		if err := db.insert(ctx, m, own, []reflect.Value{v}, nil, nil); err != nil {
			db.markForRollbackOnError(ctx, err)
			return err
		}
	}
	setDeferred(m, v, nil)
	setSaved(m, v, db.Alias())
	return fireModelSignal(context.WithValue(ctx, createdKey{}, !updated), m.goType, postSave, []reflect.Value{v})
}

// rawPKAlwaysSet reports whether SaveRaw treats the primary key pk as set even
// when it holds the Go zero value. Django treats only a None key as unset, and
// a Go key that is neither an auto field nor a relation has no unset value.
func rawPKAlwaysSet(pk *Field) bool {
	return pk.Kind != KindAuto && pk.Rel == nil
}
