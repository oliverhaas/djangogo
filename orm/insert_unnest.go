package orm

import (
	"reflect"
	"time"
)

// UnnestInsertDialect is a Dialect that inserts several rows with one array
// parameter per column, INSERT ... SELECT * FROM UNNEST(...), as Django's
// PostgreSQL backend does. The statement has as many parameters as columns,
// however many rows it inserts, which keeps the time PostgreSQL spends
// planning it short.
type UnnestInsertDialect interface {
	// UnnestArrayType returns the type of the elements of the array that
	// carries the values of f, or false when the values of f cannot travel
	// in an array.
	UnnestArrayType(f *Field) (string, bool)
}

// writeUnnestValues writes the column list of an insert of the fields of
// objs and a SELECT from UNNEST of one array per column, Django's
// SQLInsertCompiler.assemble_as_sql of PostgreSQL, and reports whether it
// did. It writes nothing and reports false, so that the insert writes a
// VALUES list, for a single row, as Django does; when the dialect is not an
// UnnestInsertDialect or declines the type of a field; when a row leaves a
// column to its database default or gives it an expression, which cannot be
// an element of an array; and when a value is not of a basic type, such as
// a value of a custom type, or does not bind, so that the VALUES list
// reports the error.
func writeUnnestValues(w *sqlWriter, fields []*Field, objs []reflect.Value, exprs insertExprs) bool {
	ud, ok := w.d.(UnnestInsertDialect)
	if !ok || w.ddl || len(objs) <= 1 || len(fields) == 0 {
		return false
	}
	types := make([]string, len(fields))
	for i, f := range fields {
		t, ok := ud.UnnestArrayType(f)
		if !ok || exprs.has(f) {
			return false
		}
		types[i] = t
	}
	columns := make([][]any, len(fields))
	for i, f := range fields {
		column := make([]any, len(objs))
		for r, obj := range objs {
			fv := obj.FieldByIndex(f.Index)
			if f.usesDBDefault(fv) {
				return false
			}
			arg, err := bindField(w.d, f, fv.Interface())
			if err != nil || !unnestable(arg) {
				return false
			}
			column[r] = arg
		}
		columns[i] = column
	}
	w.write(" (")
	for i, f := range fields {
		if i > 0 {
			w.write(", ")
		}
		w.ident(f.Column)
	}
	w.write(") SELECT * FROM UNNEST(")
	for i := range fields {
		if i > 0 {
			w.write(", ")
		}
		w.write("(")
		w.param(columns[i])
		w.write(")::" + types[i] + "[]")
	}
	w.write(")")
	return true
}

// unnestable reports whether v, a bound value, is of a basic type that the
// driver sends as an element of an array.
func unnestable(v any) bool {
	switch v.(type) {
	case nil, bool, int, int8, int16, int32, int64, float32, float64, string, time.Time:
		return true
	}
	return false
}
