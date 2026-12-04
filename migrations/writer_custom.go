package migrations

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/orm"
)

// The types the writer writes with their own code.
var (
	operationType  = reflect.TypeFor[Operation]()
	constraintType = reflect.TypeFor[orm.Constraint]()
)

// customOperation renders an operation of a type the writer does not know,
// such as an operation of another package, as a composite literal of its
// exported fields: Django's OperationWriter writes the arguments of the
// operation's deconstruct(), and the fields of a Go struct are those
// arguments. A field with its zero value is left out, as Django leaves out a
// keyword argument with its default.
func (w *writer) customOperation(op Operation) (string, error) {
	if op == nil {
		return "", fmt.Errorf("%w: nil operation", ErrNotSerializable)
	}
	src, err := w.composite(reflect.ValueOf(op), operationType)
	if err != nil {
		if errors.Is(err, ErrNotSerializable) {
			return "", err
		}
		return "", fmt.Errorf("%w: %T: %w", ErrNotSerializable, op, err)
	}
	return src, nil
}

// value renders v, a value of a field of a custom operation whose declared
// type is static. A value the migration state also holds (a FieldState, an
// Index, a constraint, an expression, a condition, a default) is written as
// the writer writes it there; another operation is written as an operation.
func (w *writer) value(v reflect.Value, static reflect.Type) (string, error) {
	if v.Kind() == reflect.Interface {
		if v.IsNil() {
			return "nil", nil
		}
		v = v.Elem()
	}
	if !v.CanInterface() {
		return "", fmt.Errorf("a value of type %s is not readable", v.Type())
	}
	t := v.Type()
	switch x := v.Interface().(type) {
	case orm.Decimal, orm.Date, orm.Time, orm.UUID, time.Duration, json.RawMessage, []byte:
		return w.defaultLiteral(x), nil
	case orm.Expr:
		return w.dbDefault(x)
	case orm.Cond:
		src, err := orm.CondSource(x, w.conditionLiteral)
		if err != nil {
			return "", fmt.Errorf("%w: %w", ErrNotSerializable, err)
		}
		w.usesORM = true
		if src == "" {
			return "orm.Cond{}", nil
		}
		return src, nil
	case FieldState:
		parts, err := w.fieldParts(x)
		if err != nil {
			return "", err
		}
		return "migrations.FieldState{" + parts + "}", nil
	case Index:
		parts, err := w.indexParts(x)
		if err != nil {
			return "", err
		}
		return "migrations.Index{" + parts + "}", nil
	case Operation:
		return w.operation(x)
	default:
		if x == orm.DefaultUUID4 {
			w.usesORM = true
			return "orm.DefaultUUID4", nil
		}
	}
	if t.Implements(constraintType) {
		src, err := w.constraint(v.Interface().(orm.Constraint))
		if err != nil {
			return "", err
		}
		// The source of a constraint is the literal of its value.
		if t.Kind() == reflect.Pointer {
			src = "&" + src
		}
		return src, nil
	}
	return w.composite(v, static)
}

// composite renders v as a Go literal of its type: a basic value, a struct or
// a pointer to a struct, a slice, an array or a map. The fields and elements
// go through value.
func (w *writer) composite(v reflect.Value, static reflect.Type) (string, error) {
	t := v.Type()
	switch t.Kind() {
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return w.basic(v, static)
	case reflect.Struct:
		return w.structLiteral(v)
	case reflect.Pointer:
		if v.IsNil() {
			return "nil", nil
		}
		if t.Elem().Kind() != reflect.Struct {
			return "", fmt.Errorf("a pointer of type %s has no Go source", t)
		}
		src, err := w.structLiteral(v.Elem())
		if err != nil {
			return "", err
		}
		return "&" + src, nil
	case reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Slice && v.IsNil() {
			return "nil", nil
		}
		typ, err := w.typeExpr(t)
		if err != nil {
			return "", err
		}
		elems := make([]string, v.Len())
		for i := range elems {
			if elems[i], err = w.value(v.Index(i), t.Elem()); err != nil {
				return "", err
			}
		}
		return typ + elementList(elems), nil
	case reflect.Map:
		if v.IsNil() {
			return "nil", nil
		}
		typ, err := w.typeExpr(t)
		if err != nil {
			return "", err
		}
		// The keys are sorted by their source, so the file does not change
		// with the iteration order of the map.
		entries := make([]string, 0, v.Len())
		iter := v.MapRange()
		for iter.Next() {
			key, err := w.value(iter.Key(), t.Key())
			if err != nil {
				return "", err
			}
			val, err := w.value(iter.Value(), t.Elem())
			if err != nil {
				return "", err
			}
			entries = append(entries, key+": "+val)
		}
		slices.Sort(entries)
		return typ + elementList(entries), nil
	}
	return "", fmt.Errorf("a value of type %s has no Go source", t)
}

// elementList renders the braces of a slice, array or map literal. The
// elements share a line unless one of them spans lines; then each gets a line
// of its own.
func elementList(elems []string) string {
	multiline := false
	for _, e := range elems {
		if strings.Contains(e, "\n") {
			multiline = true
			break
		}
	}
	if !multiline {
		return "{" + strings.Join(elems, ", ") + "}"
	}
	var b strings.Builder
	b.WriteString("{\n")
	for _, e := range elems {
		b.WriteString(e + ",\n")
	}
	b.WriteString("}")
	return b.String()
}

// structLiteral renders a struct value as a composite literal with one field
// per line. A field with its zero value is left out; an unexported field
// that is set cannot be written, as a literal of another package cannot set
// it.
func (w *writer) structLiteral(v reflect.Value) (string, error) {
	t := v.Type()
	typ, err := w.typeExpr(t)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(typ + "{")
	n := 0
	for i := range t.NumField() {
		sf, fv := t.Field(i), v.Field(i)
		if fv.IsZero() {
			continue
		}
		if !sf.IsExported() {
			return "", fmt.Errorf("the unexported field %s of %s is set", sf.Name, t)
		}
		src, err := w.value(fv, sf.Type)
		if err != nil {
			if errors.Is(err, ErrNotSerializable) {
				return "", err
			}
			return "", fmt.Errorf("field %s of %s: %w", sf.Name, t, err)
		}
		if n == 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s: %s,\n", sf.Name, src)
		n++
	}
	b.WriteString("}")
	return b.String(), nil
}

// basic renders a boolean, a string or a number. An untyped constant takes
// the type of the field it is assigned to; in an interface it takes its
// default type, so a value of another type is written with a conversion.
func (w *writer) basic(v reflect.Value, static reflect.Type) (string, error) {
	t := v.Type()
	var lit string
	constant := true
	switch t.Kind() {
	case reflect.Bool:
		lit = strconv.FormatBool(v.Bool())
	case reflect.String:
		lit = strconv.Quote(v.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		lit = strconv.FormatInt(v.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		lit = strconv.FormatUint(v.Uint(), 10)
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if math.IsInf(f, 0) || math.IsNaN(f) {
			// math.Inf and math.NaN are float64 calls, not constants.
			lit, constant = w.defaultLiteral(f), false
		} else {
			lit = strconv.FormatFloat(f, 'g', -1, t.Bits())
			// An untyped constant without a dot or an exponent is an
			// integer constant, which an interface holds as an int.
			if !strings.ContainsAny(lit, ".e") {
				lit += ".0"
			}
		}
	default:
		return "", fmt.Errorf("a value of type %s has no Go source", t)
	}
	predeclared := t.PkgPath() == ""
	switch {
	case !constant && predeclared && t.Kind() == reflect.Float64:
		return lit, nil
	case constant && t == static:
		return lit, nil
	case constant && predeclared && (t.Kind() == reflect.Bool || t.Kind() == reflect.String ||
		t.Kind() == reflect.Int || t.Kind() == reflect.Float64):
		return lit, nil
	}
	typ, err := w.typeExpr(t)
	if err != nil {
		return "", err
	}
	return typ + "(" + lit + ")", nil
}

// typeExpr renders the Go expression of the type t, with the import of the
// package of a named type. A type the file cannot name is an error: an
// unexported type of another package, a type of package main, a generic
// type, an unnamed struct, a function or a channel.
func (w *writer) typeExpr(t reflect.Type) (string, error) {
	if name := t.Name(); name != "" {
		if strings.ContainsRune(name, '[') {
			return "", fmt.Errorf("the generic type %s has no Go source", t)
		}
		if t.PkgPath() == "" {
			return name, nil
		}
		q, err := w.qualifier(t.PkgPath(), name)
		if err != nil {
			return "", err
		}
		return q + name, nil
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array, reflect.Pointer:
		elem, err := w.typeExpr(t.Elem())
		if err != nil {
			return "", err
		}
		switch t.Kind() {
		case reflect.Slice:
			return "[]" + elem, nil
		case reflect.Array:
			return "[" + strconv.Itoa(t.Len()) + "]" + elem, nil
		default:
			return "*" + elem, nil
		}
	case reflect.Map:
		key, err := w.typeExpr(t.Key())
		if err != nil {
			return "", err
		}
		elem, err := w.typeExpr(t.Elem())
		if err != nil {
			return "", err
		}
		return "map[" + key + "]" + elem, nil
	case reflect.Interface:
		if t.NumMethod() == 0 {
			return "any", nil
		}
	}
	return "", fmt.Errorf("the type %s has no Go source", t)
}

// qualifier returns what precedes the name of a declaration of the package
// pkg in the file: nothing for the package of the file, the package name and
// a dot otherwise, and it marks the import.
func (w *writer) qualifier(pkg, name string) (string, error) {
	if pkg == w.importPath {
		return "", nil
	}
	if pkg == "main" {
		return "", fmt.Errorf("a file cannot import the type %s of package main", name)
	}
	if !token.IsExported(name) {
		return "", fmt.Errorf("another package can only refer to an exported type, not %s.%s", pkg, name)
	}
	switch pkg {
	case migrationsImportPath:
		return "migrations.", nil
	case ormImportPath:
		w.usesORM = true
		return "orm.", nil
	case "encoding/json":
		w.usesJSON = true
		return "json.", nil
	case "math":
		w.usesMath = true
		return "math.", nil
	case "time":
		w.usesTime = true
		return "time.", nil
	}
	return w.importName(pkg) + ".", nil
}

// isStdImportPath reports whether path is a package of the standard
// library, whose first path element has no dot, as goimports decides it.
func isStdImportPath(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}
