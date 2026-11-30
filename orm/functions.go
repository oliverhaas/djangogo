package orm

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/oliverhaas/djangogo/validators"
)

// fieldOrExpr returns x as an expression, with a string naming a field: the
// arguments of Django's functions are read so. Any other value that is not an
// Expr is a literal.
func fieldOrExpr(x any) Expr {
	if key, ok := x.(string); ok {
		return F(key)
	}
	return toExpr(x)
}

// function builds a call of the SQL function fn of one argument. arg is a
// field key or an Expr: like Django's functions, a string names a field. Pass
// Value("text") for a literal. output is the kind of the result when typed
// is set; otherwise the result has the kind of the argument.
func function(fn string, arg any, output Kind, typed bool) Expr {
	a := fieldOrExpr(arg)
	return Expr{kind: exprFunc, fn: fn, arg: &a, output: output, typed: typed}
}

// Lower returns arg in lower case, Django's Lower. arg is a field key such as
// "name", or an Expr.
func Lower(arg any) Expr { return function("LOWER", arg, 0, false) }

// Upper returns arg in upper case, Django's Upper.
func Upper(arg any) Expr { return function("UPPER", arg, 0, false) }

// Length returns the number of characters of arg, Django's Length. The value
// is an int64, and nil when arg is NULL.
func Length(arg any) Expr { return function("LENGTH", arg, KindInt, true) }

// Trim returns arg without leading and trailing spaces, Django's Trim.
func Trim(arg any) Expr { return function("TRIM", arg, 0, false) }

// LTrim returns arg without leading spaces, Django's LTrim.
func LTrim(arg any) Expr { return function("LTRIM", arg, 0, false) }

// RTrim returns arg without trailing spaces, Django's RTrim.
func RTrim(arg any) Expr { return function("RTRIM", arg, 0, false) }

// Abs returns the absolute value of arg, Django's Abs. The value has the kind
// of arg, and is nil when arg is NULL.
func Abs(arg any) Expr { return function("ABS", arg, 0, false) }

// fnConcat marks the exprCall of Concat, which is written with || and not as
// a call.
const fnConcat = "CONCAT"

// call builds a call of the SQL function fn of several arguments, each a
// field key or an Expr.
func call(fn string, args []any) Expr {
	exprs := make([]Expr, len(args))
	for i, a := range args {
		exprs[i] = fieldOrExpr(a)
	}
	return Expr{kind: exprCall, fn: fn, args: exprs}
}

// Coalesce returns the first of its arguments that is not NULL, Django's
// Coalesce. Each argument is a field key or an Expr; pass Value("text") for a
// literal. It takes at least two arguments:
//
//	Annotate("display_name", orm.Coalesce("alias", "name"))
//	Annotate("total", orm.Coalesce(orm.Sum("views"), orm.Value(0)))
func Coalesce(args ...any) Expr { return call("COALESCE", args) }

// Greatest returns the largest of its arguments, Django's Greatest. Each
// argument is a field key or an Expr; pass Value(3) for a literal. It takes
// at least two arguments. PostgreSQL skips a NULL argument and gives NULL
// only when all are NULL; SQLite, where it is MAX(a, b, ...), gives NULL when
// one is NULL, as Django documents.
func Greatest(args ...any) Expr { return call("GREATEST", args) }

// Least returns the smallest of its arguments, Django's Least, MIN(a, b, ...)
// on SQLite. NULL arguments behave as for Greatest.
func Least(args ...any) Expr { return call("LEAST", args) }

// NullIf returns NULL when a equals b, and a otherwise, Django's NullIf. Each
// argument is a field key or an Expr; pass Value("") for a literal:
//
//	Annotate("alias", orm.NullIf("alias", "name"))
func NullIf(a, b any) Expr { return call("NULLIF", []any{a, b}) }

// fnCollate marks the exprCall of Collate, whose value is the collation name.
const fnCollate = "COLLATE"

// fnNow marks the exprCall of Now, which has no arguments.
const fnNow = "NOW"

// collationName matches a valid collation name, Django's Collate.collation_re.
var collationName = regexp.MustCompile(`^[\p{L}\p{N}_-]+$`)

// Collate reads arg with the collation collation, Django's Collate: the
// SQL is arg COLLATE "collation". arg is a field key or an Expr. The name is
// quoted as an identifier, and one that is not letters, digits, "_" and "-"
// makes the query fail with Django's message. Collation names depend on the
// database, such as "nocase" on SQLite or "sv-x-icu" on PostgreSQL:
//
//	Filter("alias", orm.Collate(orm.Value("a"), "nocase"))
//	OrderBy(orm.Collate("alias", "binary"))
func Collate(arg any, collation string) Expr {
	return Expr{kind: exprCall, fn: fnCollate, args: []Expr{fieldOrExpr(arg)}, value: collation}
}

// Now returns the current date and time of the database, Django's Now. On
// PostgreSQL it is STATEMENT_TIMESTAMP(), the time at the start of the
// statement and not of the transaction. On SQLite it is
// STRFTIME('%Y-%m-%d %H:%M:%f', 'NOW'), in UTC with millisecond precision:
//
//	Update(ctx, "published", orm.Now())
//	Filter("published__lte", orm.Now())
func Now() Expr { return Expr{kind: exprCall, fn: fnNow} }

// fnJSONArray marks the exprCall of JSONArray.
const fnJSONArray = "JSON_ARRAY"

// fnJSONObject marks the exprCall of JSONObject, whose arguments alternate a
// key, a string Value, and a value.
const fnJSONObject = "JSON_OBJECT"

// JSONArray returns a JSON array of its arguments, Django's JSONArray. Each
// argument is a field key or an Expr; pass Value(1) for a literal. A NULL
// argument is a JSON null, and an argument that is a JSONArray or a JSONObject
// nests. The value is a json.RawMessage:
//
//	Annotate("names", orm.JSONArray("name", orm.Lower("alias"), orm.Value(30)))
//
// On PostgreSQL it is JSONB_BUILD_ARRAY, with each argument cast to its type
// as Django does, and on SQLite JSON_ARRAY.
func JSONArray(args ...any) Expr { return call(fnJSONArray, args) }

// JSONObject returns a JSON object, Django's JSONObject. Its arguments
// alternate a key, a string, and a value, a field key or an Expr, in the
// order of Django's keyword arguments:
//
//	Annotate("info", orm.JSONObject("name", orm.Lower("name"), "alias", "alias"))
//
// A query fails with an error for an odd number of arguments or a key that is
// not a string. On PostgreSQL it is JSONB_BUILD_OBJECT, which orders the keys
// as JSONB does, and on SQLite JSON_OBJECT.
func JSONObject(pairs ...any) Expr {
	exprs := make([]Expr, len(pairs))
	for i, x := range pairs {
		if i%2 == 0 {
			exprs[i] = Value(x)
		} else {
			exprs[i] = fieldOrExpr(x)
		}
	}
	return Expr{kind: exprCall, fn: fnJSONObject, args: exprs}
}

// resolveJSON binds JSONArray or JSONObject.
func (c *compiler) resolveJSON(e Expr) (sqlNode, error) {
	object := e.fn == fnJSONObject
	if object && len(e.args)%2 != 0 {
		return nil, fmt.Errorf("orm: JSONObject takes pairs of a key and a value, not %d arguments", len(e.args))
	}
	pg := c.d.Name() == "postgres"
	args := make([]sqlNode, len(e.args))
	for i, a := range e.args {
		key := object && i%2 == 0
		if _, ok := a.value.(string); key && !ok {
			return nil, fmt.Errorf("orm: the JSONObject key %v is a %T, not a string", a.value, a.value)
		}
		n, err := c.resolveExpr(a)
		if err != nil {
			return nil, err
		}
		if _, cast := n.(convertNode); pg && (key || !cast && n.vtype() != typeUnknown) {
			kind := valueKind(n.vtype())
			n = convertNode{inner: n, to: &Field{Kind: kind}, input: kind}
		}
		args[i] = n
	}
	fn := e.fn
	if pg {
		fn = map[string]string{fnJSONArray: "JSONB_BUILD_ARRAY", fnJSONObject: "JSONB_BUILD_OBJECT"}[fn]
	}
	return callNode{fn: fn, args: args, typ: typeJSON}, nil
}

// callNames are the Django names of the functions of call, by SQL name.
var callNames = map[string]string{
	"COALESCE": "Coalesce",
	fnConcat:   "Concat",
	"GREATEST": "Greatest",
	"LEAST":    "Least",
	"NULLIF":   "NullIf",
}

// Concat joins the text of its arguments, Django's Concat. Each argument is a
// field key or an Expr; pass Value(" - ") for a literal. A NULL argument
// counts as the empty text, and one that is not text is cast to text. It
// takes at least two arguments, and the value is a string:
//
//	Annotate("label", orm.Concat("name", orm.Value(" ("), "goes_by", orm.Value(")")))
func Concat(args ...any) Expr { return call(fnConcat, args) }

// resolveCall binds Coalesce, Collate, Concat, Greatest, JSONArray,
// JSONObject, Least, NullIf, Now, the text functions of resolveText, the
// math functions of several or no arguments, and Extract and Trunc. Concat
// casts each argument that is not text to text on every dialect, as Cast
// does. Django's ConcatPair casts on PostgreSQL only and leaves the
// conversion to the || of SQLite, which gives the same text. Greatest and
// Least are MAX and MIN on SQLite.
func (c *compiler) resolveCall(e Expr) (sqlNode, error) {
	switch e.fn {
	case fnChr, fnLeft, fnLPad, fnMD5, fnOrd, fnRepeat, fnReplace, fnReverse,
		fnRight, fnRPad, fnSHA1, fnSHA224, fnSHA256, fnSHA384, fnSHA512, fnStrIndex, fnSubstr:
		return c.resolveText(e)
	case fnATan2, fnLog, fnMod, fnPi, fnPower, fnRandom, fnRound:
		return c.resolveMath(e)
	case fnJSONArray, fnJSONObject:
		return c.resolveJSON(e)
	case fnExtract, fnTrunc, fnTruncDate, fnTruncTime:
		return c.resolveDatetime(e)
	case fnNow:
		if c.d.Name() == "sqlite" {
			return rawNode{sql: "STRFTIME('%Y-%m-%d %H:%M:%f', 'NOW')", typ: typeTime}, nil
		}
		return rawNode{sql: "STATEMENT_TIMESTAMP()", typ: typeTime}, nil
	case fnCollate:
		collation, _ := e.value.(string)
		if !collationName.MatchString(collation) {
			return nil, fmt.Errorf("orm: invalid collation name: %s.", validators.PyRepr(collation)) //nolint:revive,staticcheck // Django's message
		}
		arg, err := c.resolveExpr(e.args[0])
		if err != nil {
			return nil, err
		}
		return collateNode{inner: arg, collation: collation}, nil
	}
	if len(e.args) < 2 {
		return nil, fmt.Errorf("orm: %s must take at least two expressions", callNames[e.fn])
	}
	args := make([]sqlNode, len(e.args))
	for i, a := range e.args {
		n, err := c.resolveExpr(a)
		if err != nil {
			return nil, err
		}
		if e.fn == fnConcat && n.vtype() != typeString {
			n = convertNode{inner: n, to: &Field{Kind: KindText}, input: valueKind(n.vtype())}
		}
		args[i] = n
	}
	fn := e.fn
	switch {
	case fn == fnConcat:
		return concatNode{args: args}, nil
	case fn == "GREATEST" && c.d.Name() == "sqlite":
		fn = "MAX"
	case fn == "LEAST" && c.d.Name() == "sqlite":
		fn = "MIN"
	}
	return callNode{fn: fn, args: args}, nil
}

// Cast converts arg to the type of the field to, Django's Cast. arg is a
// field key or an Expr, or another Go value as a literal. Of to only Kind,
// MaxLength, MaxDigits and DecimalPlaces count: they give the SQL type, the
// one a column of the field has, and the Go type the value is read as.
//
//	Annotate("age_text", orm.Cast("age", orm.Field{Kind: orm.KindChar, MaxLength: 255}))
//	Annotate("day", orm.Cast("start_datetime", orm.Field{Kind: orm.KindDate}))
//
// A KindChar without MaxLength casts to TEXT. A datetime is cast to a date or
// a time of day in TransformTimeZone, and a date is midnight in that zone.
// SQLite has no date and time types: there a cast to a datetime, a date or a
// time of day converts the text, and a cast to a VARCHAR or a DECIMAL keeps
// the length and the digits of the value, which PostgreSQL cuts and rounds.
func Cast(arg any, to Field) Expr {
	a := fieldOrExpr(arg)
	f := Field{Kind: to.Kind, MaxLength: to.MaxLength, MaxDigits: to.MaxDigits, DecimalPlaces: to.DecimalPlaces}
	return Expr{kind: exprCast, arg: &a, castTo: &f}
}

// ExpressionWrapper returns expr read as a value of the field output, Django's
// ExpressionWrapper. It gives the type of a combination that the ORM does not
// infer, such as a duration times a number, and of a NULL, which has no type
// of its own. Of output only Kind counts:
//
//	Annotate("doubled", orm.ExpressionWrapper(orm.F("duration").Mul(2), orm.Field{Kind: orm.KindDuration}))
//	orm.ExpressionWrapper(orm.Value(nil), orm.Field{Kind: orm.KindDate})
//
// The second is Django's Value(None, output_field=DateField()). Unlike Cast,
// the wrapper converts nothing: the SQL is that of expr. A Value wrapped as
// KindJSON is bound as its JSON text, Django's Value(v,
// output_field=JSONField()):
//
//	orm.ExpressionWrapper(orm.Value(map[string]any{"foo": "bar"}), orm.Field{Kind: orm.KindJSON})
//
// expr is an Expr, a condition such as orm.Q("age__lt", 40), whose value is
// true where the condition holds, or a queryset, read as its Subquery. Any
// other value is a Value:
//
//	Annotate("under_40", orm.ExpressionWrapper(orm.Q("age__lt", 40), orm.Field{Kind: orm.KindBool}))
func ExpressionWrapper(expr any, output Field) Expr {
	f := Field{Kind: output.Kind}
	e := toExpr(expr)
	return Expr{kind: exprWrap, arg: &e, castTo: &f}
}

// CastDialect is an optional capability of a Dialect whose CAST does not
// convert every value as Django's Cast does, such as SQLite's, which has no
// date and time types. CastSQL returns the SQL that converts a value of kind
// input to typ, the column type of kind output, as a template like the one of
// TransformDialect, or ok false for CAST(value AS typ). tzname is the time
// zone a datetime is read in (TransformTimeZone).
type CastDialect interface {
	CastSQL(input, output Kind, typ, tzname string) (template string, params []any, ok bool)
}

// outputKind returns the kind of the value of e when the expression it
// transforms has kind input: the kind of Django's output_field of a function
// such as Length, Left or Cast, and input for the others.
func (e Expr) outputKind(input Kind) Kind {
	switch e.kind {
	case exprFunc:
		if e.typed {
			return e.output
		}
		k := e.arg.outputKind(input)
		if e.numeric && k != KindDecimal {
			return KindFloat
		}
		return k
	case exprCast, exprWrap:
		return e.castTo.Kind
	case exprNot, exprLookup, exprCond:
		return KindBool
	case exprRawSQL:
		if e.hasOutput {
			return e.output
		}
	case exprCall:
		switch e.fn {
		case fnFunc:
			if e.hasOutput {
				return e.output
			}
			if len(e.args) > 0 {
				return e.args[0].outputKind(input)
			}
		case fnOrd, fnStrIndex:
			return KindInt
		case fnConcat:
			return KindText
		case fnChr, fnLeft, fnLPad, fnRepeat, fnRight, fnRPad, fnSubstr:
			return KindChar
		case fnMD5, fnReplace, fnReverse, fnSHA1, fnSHA224, fnSHA256, fnSHA384, fnSHA512:
			// Django gives these no output_field, so the value has the
			// field of the argument.
			return e.args[0].outputKind(input)
		case fnNow:
			return KindDateTime
		case fnJSONArray, fnJSONObject:
			return KindJSON
		case fnExtract:
			return KindInt
		case fnTrunc:
			if e.hasOutput {
				return e.output
			}
			return e.args[0].outputKind(input)
		case fnTruncDate:
			return KindDate
		case fnTruncTime:
			return KindTime
		}
	case exprWindow:
		return e.arg.outputKind(input)
	case exprWindowFunc:
		if e.typed {
			return e.output
		}
	case exprKeyTransform:
		if e.typed {
			return e.output
		}
		return KindJSON
	}
	return input
}

// kindRegistry holds functions by name for the values of each kind: the
// transforms of RegisterTransform and the lookups of RegisterLookup.
type kindRegistry[F any] struct {
	mu     sync.RWMutex
	byKind map[Kind][]*kindEntry[F]
}

// kindEntry is a function of a kindRegistry and its name.
type kindEntry[F any] struct {
	name string
	fn   F
}

// add registers fn as name for kind k and returns the function that removes
// it again.
func (r *kindRegistry[F]) add(k Kind, name string, fn F) (remove func()) {
	e := &kindEntry[F]{name: name, fn: fn}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byKind == nil {
		r.byKind = map[Kind][]*kindEntry[F]{}
	}
	r.byKind[k] = append(r.byKind[k], e)
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.byKind[k] = slices.DeleteFunc(r.byKind[k], func(x *kindEntry[F]) bool { return x == e })
	}
}

// get returns the function that add registered last as name for kind k.
func (r *kindRegistry[F]) get(k Kind, name string) (F, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.byKind[k]
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].name == name {
			return list[i].fn, true
		}
	}
	var zero F
	return zero, false
}

// names returns the names registered for kind k, each once.
func (r *kindRegistry[F]) names(k Kind) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var names []string
	for _, e := range r.byKind[k] {
		if !slices.Contains(names, e.name) {
			names = append(names, e.name)
		}
	}
	return names
}

// registeredTransform is a transform of RegisterTransform or
// RegisterBilateralTransform.
type registeredTransform struct {
	fn func(arg any) Expr
	// bilateral applies the transform to the value of the lookup as well.
	bilateral bool
}

// transformRegistry holds the transforms of RegisterTransform and
// RegisterBilateralTransform by field kind.
var transformRegistry kindRegistry[registeredTransform]

// lookupRegistry holds the lookups of RegisterLookup by field kind.
var lookupRegistry kindRegistry[func(lhs, rhs any) Expr]

// RegisterTransform makes fn the transform name of the fields of kind k,
// Django's Field.register_lookup with a Transform such as Lower. After
//
//	orm.RegisterTransform(orm.KindChar, "lower", orm.Lower)
//
// the key "name__lower" is the lowercased name in Filter ("name__lower",
// "john smith"), Values, OrderBy and F, and the lookups that follow it
// compare the lowercased value ("name__lower__startswith"). The transform
// also follows an annotation whose value has kind k, such as
// "first_initial__lower" after Annotate("first_initial", orm.Left("name", 1)).
// fn gets the transformed value and returns the expression of the
// transform. The value of the transform has the kind of Django's
// output_field of the result of fn: an integer for Length and Ord, KindChar
// for Left, and kind k for Lower and Reverse.
//
// The transform applies to kind k only, where Django's registration on
// CharField also covers its subclasses: register it for KindSlug, KindEmail
// and KindURL as well where they need it. A later registration of a name
// takes the place of an earlier one. RegisterTransform returns the function
// that removes the transform again. It panics on an empty name, a name with
// "__" or a nil fn.
func RegisterTransform(k Kind, name string, fn func(arg any) Expr) (unregister func()) {
	return registerTransform("RegisterTransform", k, name, fn, false)
}

// RegisterBilateralTransform is RegisterTransform for a transform that also
// applies to the value the transformed value is compared with, Django's
// Transform with bilateral = True. After
//
//	orm.RegisterBilateralTransform(orm.KindChar, "upper", orm.Upper)
//
// Filter("name__upper", "doe") compares UPPER(name) with UPPER('doe'), and
// matches "Doe" as well as "doe". The bilateral transforms of a key apply to
// the value in the order of the key: to each value of an "in" or "range"
// lookup, and to an expression such as F("alias") as well as to a Go value.
// The value of an "isnull" lookup stays as it is, and a queryset as the
// value is an error.
func RegisterBilateralTransform(k Kind, name string, fn func(arg any) Expr) (unregister func()) {
	return registerTransform("RegisterBilateralTransform", k, name, fn, true)
}

// registerTransform registers fn as the transform name of kind k for the
// function caller.
func registerTransform(caller string, k Kind, name string, fn func(arg any) Expr, bilateral bool) func() {
	if name == "" || strings.Contains(name, lookupSep) || fn == nil {
		panic(fmt.Sprintf("orm: %s needs a name without %q and a function", caller, lookupSep))
	}
	return transformRegistry.add(k, name, registeredTransform{fn: fn, bilateral: bilateral})
}

// RegisterLookup makes fn the lookup name of the values of kind k, Django's
// Field.register_lookup with a Lookup. After
//
//	orm.RegisterLookup(orm.KindInt, "div3", func(lhs, rhs any) orm.Expr {
//		return orm.Exact(orm.Mod(lhs, 3), rhs)
//	})
//
// Filter("age__div3", 1) matches the rows whose age leaves 1 when divided by
// 3. fn gets the value of the key and the value of the lookup, each as an
// Expr, and returns the condition of the lookup: a lookup expression such as
// Exact, or a combination of them. A lookup expression fits fn as it is:
// RegisterLookup(orm.KindChar, "sw", orm.StartsWith) makes "name__sw" the
// "startswith" lookup. A value of the lookup is bound as a value of the field,
// or of kind k after a transform: a model instance stands for its primary
// key, and a queryset is a Subquery. A nil value is an error, except for a
// lookup named "exact" or "iexact", where it tests for NULL, as Django turns
// exact=None into isnull=True.
//
// The lookup applies to a field of kind k, to an annotation whose value has
// kind k, and after a transform whose value has kind k, such as the integer
// of "birthdate__year__div3". It takes the place of a built-in lookup of the
// same name, such as "exact", and of a transform of the same name at the end
// of a key, as Django tries the lookups of a value first. A relation keeps
// its lookups. As with RegisterTransform, the lookup applies to kind k only,
// and a later registration of a name takes the place of an earlier one.
// RegisterLookup returns the function that removes the lookup again. It
// panics on an empty name, a name with "__" or a nil fn.
func RegisterLookup(k Kind, name string, fn func(lhs, rhs any) Expr) (unregister func()) {
	if name == "" || strings.Contains(name, lookupSep) || fn == nil {
		panic(fmt.Sprintf("orm: RegisterLookup needs a name without %q and a function", lookupSep))
	}
	return lookupRegistry.add(k, name, fn)
}

// registered returns the function of the transform name of kind k that
// RegisterTransform or RegisterBilateralTransform registered last.
func registered(k Kind, name string) (func(arg any) Expr, bool) {
	rt, ok := transformRegistry.get(k, name)
	return rt.fn, ok
}

// registeredNames returns the names of the transforms of kind k that
// RegisterTransform and RegisterBilateralTransform registered, each once.
func registeredNames(k Kind) []string {
	return transformRegistry.names(k)
}
