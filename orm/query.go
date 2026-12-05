package orm

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// query is the type-independent description of a queryset: what to filter,
// join, order, group, and project. QuerySet[T], ValuesQuerySet, and
// ValuesListQuerySet are thin shells around it, and the compiler turns it into
// SQL. A query is treated as immutable: every builder works on a clone.
type query struct {
	db    *DB
	model *Model
	// routing is the handle made by Routing that the queryset started on,
	// whose routers chose db. It is nil for a queryset of any other handle.
	routing *DB
	// hints are the hints that the routers get for the queryset, Django's
	// _hints: "instance" for a queryset of a related manager.
	hints Hints
	// filters holds one condition per Filter or Exclude call, in call order.
	// The order matters: each call may change the type of the joins it uses.
	filters []Cond
	// merges holds the querysets that And, Or and Xor merged into the
	// query, in call order.
	merges      []filterMerge
	m2mFilter   *m2mCoreFilter
	m2mPrefetch *m2mPrefetchFilter
	// prefetchSlice holds the slice of a Prefetch queryset, which the
	// statement applies to the rows of each parent.
	prefetchSlice   *prefetchSlice
	orders          []orderTerm
	explicitOrder   bool
	selectRelated   []string
	prefetchRelated []Prefetch
	prefetchedList  any
	// known holds the owner of a reverse manager, which each row it loads
	// relates to, and those that And, Or and Xor merged in, Django's
	// _known_related_objects.
	known       knownObjects
	annotations []annotation
	values      *valuesSpec
	limit       int // -1 means no limit
	offset      int // 0 means no offset
	distinct    bool
	// distinctFields are the keys of Distinct(fields...): the statement
	// keeps one row for each value of them (DISTINCT ON).
	distinctFields []string
	// forUpdate locks the selected rows (SELECT ... FOR UPDATE) with the
	// options of lock.
	forUpdate bool
	lock      lockConfig
	// none reports a queryset of None, which matches no row and runs no
	// statement.
	none bool
	// against replaces the columns of the model's own table with the values
	// of one instance, for checking a constraint against it.
	against map[*Field]*instanceValue
	// deferred holds the keys of Defer and Only, Django's deferred_loading:
	// the fields not to load, or the only fields to load when only is set.
	deferred []string
	only     bool
	// keep holds fields that are loaded whatever Defer and Only say.
	keep []*Field
	// refresh reports the query of RefreshFromDB, which copies the loaded
	// fields itself, so the model needs no orm.RelCache to load some of them.
	refresh bool
	// zone is the current time zone of the context the query runs in, which
	// at sets: the zone the transforms of a datetime read it in. Nil is UTC.
	zone *time.Location
	// filtered holds the filtered relations that Annotate and Alias named,
	// in call order.
	filtered []*filteredRelation
	// combinator is "union", "intersection" or "difference" for a query
	// made by Union, UnionAll, Intersection or Difference, whose rows are
	// those of the combined queries, the first of them the query it was
	// called on. combinatorAll marks UnionAll, which keeps duplicates.
	combinator    string
	combinatorAll bool
	combined      []*query
	// extra holds the Select columns of Extra in the order of their names,
	// Django's extra, and extraTables its Tables, Django's extra_tables.
	extra       []extraSelect
	extraTables []string
	err         error
}

// orderTerm is one ORDER BY term: a field key or annotation name, or the
// expression expr, descending when desc is set, or a random order when random
// is set.
type orderTerm struct {
	key    string
	desc   bool
	random bool
	// expr is the expression of an Expr or OrderExpr term, nil for a key.
	expr       *Expr
	nullsFirst bool
	nullsLast  bool
	// directed reports a term of an OrderExpr, which keeps its direction
	// when a model orders by a relation to the model whose default ordering
	// holds it.
	directed bool
	// extra marks a term of Extra.OrderBy, which may name a column of a
	// table as it is, "table.column".
	extra bool
}

// annotation is a named expression added by Annotate.
type annotation struct {
	name string
	expr Expr
	// filters is the number of Filter and Exclude calls before the Annotate
	// call. The compiler resolves the annotation between those filters and
	// the later ones, so that it reuses the joins of the earlier filters, as
	// Django does.
	filters int
	// merges is the number of merges by And, Or and Xor before the Annotate
	// call, which the compiler resolves before the annotation likewise.
	merges int
	// alias marks an annotation of Alias, which the rows do not select.
	alias bool
}

// valuesSpec records a Values or ValuesList call.
type valuesSpec struct {
	// keys are the requested keys; empty means every field of the model.
	keys []string
	// annotated is the number of annotation names that existed when Values
	// was called. Annotations added later are appended to the output.
	annotated int
	// groups reports that Values was called before any aggregate annotation, so
	// the keys form the GROUP BY (Django's values().annotate() idiom).
	groups bool
	// groupKeys are the keys of earlier Values calls that still group the
	// rows: ValuesQuerySet.Values after an aggregate keeps the GROUP BY of
	// the Values it replaces, as Django's set_values keeps group_by.
	groupKeys []string
	// extraKeys are the keys that name Select columns of Extra when Values
	// was called, Django's extra mask: a later Extra adds no column.
	extraKeys []string
}

// newQuery returns the empty query for model T on db.
//
// On a handle made by Routing, the query runs on the database that the
// routers choose for a read of m, and forWrite moves it to the one they
// choose for a write. A query keeps the handle it runs on, which never
// routes, so only the querysets started on a routing handle ask the
// routers.
func newQuery(db *DB, m *Model) *query {
	return newHintedQuery(db, m, nil)
}

// newHintedQuery returns the empty query for model T on db whose routers get
// hints, Django's _hints.
func newHintedQuery(db *DB, m *Model, hints Hints) *query {
	q := &query{db: db, model: m, limit: -1, err: swappedError(m), hints: hints}
	if db != nil && db.routes != nil {
		q.routing = db
		to, err := db.route(m, false, hints)
		q.db = to
		q.setErr(err)
	}
	return q
}

// forWrite returns q on the database that the routers of its handle choose
// for a write, Django's _for_write. A query not started on a handle made by
// Routing returns itself.
func (q *query) forWrite() *query {
	if q.routing == nil {
		return q
	}
	cp := q.clone()
	to, err := q.routing.route(q.model, true, q.hints)
	cp.db = to
	cp.setErr(err)
	return cp
}

// clone returns a copy of q whose slices are not shared with q, so that a
// change to the clone never reaches the receiver.
func (q *query) clone() *query {
	cp := *q
	cp.filters = append([]Cond(nil), q.filters...)
	cp.merges = slices.Clone(q.merges)
	cp.orders = append([]orderTerm(nil), q.orders...)
	cp.selectRelated = append([]string(nil), q.selectRelated...)
	cp.prefetchRelated = append([]Prefetch(nil), q.prefetchRelated...)
	cp.prefetchedList = nil
	cp.annotations = append([]annotation(nil), q.annotations...)
	cp.deferred = slices.Clone(q.deferred)
	cp.keep = slices.Clone(q.keep)
	cp.filtered = slices.Clone(q.filtered)
	cp.combined = slices.Clone(q.combined)
	cp.extra = slices.Clone(q.extra)
	cp.extraTables = slices.Clone(q.extraTables)
	if q.values != nil {
		v := *q.values
		v.keys = append([]string(nil), q.values.keys...)
		v.groupKeys = slices.Clone(q.values.groupKeys)
		v.extraKeys = slices.Clone(q.values.extraKeys)
		cp.values = &v
	}
	return &cp
}

// subquery implements AnyQuerySet, so that a query can be the value of an
// "in" lookup of another.
func (q *query) subquery() *query { return q }

// withLimit returns a clone capped to at most n rows, or that fails with
// errNegativeIndex when n is negative.
func (q *query) withLimit(n int) *query {
	cp := q.clone()
	if n < 0 {
		cp.setErr(errNegativeIndex)
		return cp
	}
	cp.limit = n
	return cp
}

// withOffset returns a clone that skips the first n rows, or that fails
// with errNegativeIndex when n is negative.
func (q *query) withOffset(n int) *query {
	cp := q.clone()
	if n < 0 {
		cp.setErr(errNegativeIndex)
		return cp
	}
	cp.offset = n
	return cp
}

// setErr records err unless an error is already recorded: the first error wins.
func (q *query) setErr(err error) {
	if q.err == nil {
		q.err = err
	}
}

// filter returns a clone restricted by the conditions in args, negated as a
// whole for Exclude, as Django negates exclude(a=1, b=2) to NOT (a AND b).
func (q *query) filter(args []any, negate bool) *query {
	cp := q.clone()
	op := "filter"
	if negate {
		op = "exclude"
	}
	if err := q.combinedErr(op); err != nil {
		cp.setErr(err)
		return cp
	}
	cond, err := parseConds(args)
	if err != nil {
		cp.setErr(err)
		return cp
	}
	if cond.empty() {
		return cp
	}
	if negate {
		cond = cond.Not()
	}
	cp.filters = append(cp.filters, cond)
	return cp
}

// parseOrderTerms turns raw ordering field strings (e.g. "-pub_date", "?")
// into orderTerms.
func parseOrderTerms(fields []string) []orderTerm {
	out := make([]orderTerm, 0, len(fields))
	for _, field := range fields {
		if field == "?" {
			out = append(out, orderTerm{random: true})
			continue
		}
		desc := strings.HasPrefix(field, "-")
		key := strings.TrimPrefix(strings.TrimPrefix(field, "-"), "+")
		out = append(out, orderTerm{key: key, desc: desc})
	}
	return out
}

// effectiveOrders returns the ordering terms that apply to q: the explicit
// OrderBy terms when OrderBy was called, or the model's Meta.Ordering
// otherwise. A query with an aggregate annotation groups its rows and drops
// Meta.Ordering, as Django's compiler does for any GROUP BY.
func (q *query) effectiveOrders() []orderTerm {
	if q.explicitOrder {
		return q.orders
	}
	if q.hasAggregates() {
		return nil
	}
	if q.model != nil && len(q.model.ordering) > 0 {
		return q.model.ordering
	}
	return nil
}

// ordered implements QuerySet.Ordered.
func (q *query) ordered() bool {
	return q.none || len(q.effectiveOrders()) > 0
}

// setNone returns a clone that matches no row, Django's set_empty.
func (q *query) setNone() *query {
	cp := q.clone()
	cp.none = true
	return cp
}

// orderBy returns a clone with the given keys appended to the explicit
// ordering, replacing any default Meta.Ordering. No keys clears the ordering.
func (q *query) orderBy(fields []string) *query {
	args := make([]any, len(fields))
	for i, f := range fields {
		args[i] = f
	}
	return q.orderByArgs(args)
}

// orderByArgs is orderBy for the arguments of OrderBy: keys, Exprs and
// OrderExprs.
func (q *query) orderByArgs(args []any) *query {
	cp := q.clone()
	cp.explicitOrder = true
	if len(args) == 0 {
		cp.orders = nil
		return cp
	}
	terms, err := parseOrderArgs(args)
	if err != nil {
		cp.setErr(err)
		return cp
	}
	cp.orders = append(cp.orders, terms...)
	return cp
}

// clearOrdering returns a clone without ordering, Meta.Ordering included,
// as Django's clear_ordering(force=False): a sliced query, one with DISTINCT
// ON fields and one that locks its rows keep their ordering.
func (q *query) clearOrdering() *query {
	if q.limit >= 0 || q.offset > 0 || len(q.distinctFields) > 0 || q.forUpdate {
		return q
	}
	return q.orderByArgs(nil)
}

// errReverseSliced refuses to reverse a sliced query, as Django raises a
// TypeError.
var errReverseSliced = errors.New("orm: cannot reverse a query once a slice has been taken")

// reversed returns a clone with every effective ordering term flipped, and
// the NULLS FIRST and NULLS LAST of an expression swapped, as Django's
// reverse_ordering. An unordered query is ordered by descending primary key,
// as Django's reverse of the default "pk" ordering used by first() and
// last().
func (q *query) reversed() *query {
	cp := q.clone()
	if q.sliced() {
		cp.setErr(errReverseSliced)
		return cp
	}
	terms := cp.effectiveOrders()
	cp.explicitOrder = true
	if len(terms) == 0 {
		cp.orders = []orderTerm{{key: "pk", desc: true}}
		return cp
	}
	cp.orders = make([]orderTerm, len(terms))
	copy(cp.orders, terms)
	for i := range cp.orders {
		o := &cp.orders[i]
		o.desc = !o.desc
		o.nullsFirst, o.nullsLast = o.nullsLast, o.nullsFirst
	}
	return cp
}

// annotate returns a clone with the named expressions in args added. args
// holds alternating names and expressions, or bare aggregates, which take
// their default alias.
func (q *query) annotate(args []any) *query { return q.addAnnotations(args, false) }

// alias is annotate for Alias: the expressions are not selected.
func (q *query) alias(args []any) *query { return q.addAnnotations(args, true) }

// addAnnotations implements annotate and, with alias set, alias.
func (q *query) addAnnotations(args []any, alias bool) *query {
	cp := q.clone()
	op := "annotate"
	if alias {
		op = "alias"
	}
	if err := q.combinedErr(op); err != nil {
		cp.setErr(err)
		return cp
	}
	annots, err := parseAnnotations(args, "annotations")
	if err != nil {
		cp.setErr(err)
		return cp
	}
	for _, a := range annots {
		if cp.fieldConflict(a.name) {
			cp.setErr(fmt.Errorf("orm: the annotation '%s' conflicts with a field on the model", a.name))
			return cp
		}
		if a.expr.kind == exprFilteredRelation {
			if err := cp.addFilteredRelation(a.name, a.expr); err != nil {
				cp.setErr(err)
				return cp
			}
			continue
		}
		a.filters = len(cp.filters)
		a.merges = len(cp.merges)
		a.alias = alias
		cp.annotations = append(cp.annotations, a)
	}
	return cp
}

// fieldConflict reports whether an annotation cannot take name because a
// field has it. After Values only its keys count, as Django checks the
// names against the _fields of values(), so that an annotation can take the
// name of a field that the rows no longer select.
func (q *query) fieldConflict(name string) bool {
	if q.values != nil {
		return slices.Contains(q.values.keys, name)
	}
	if q.model == nil {
		return false
	}
	_, _, ok := lookupName(q.model, name)
	return ok
}

// annotationNames returns the names of the annotations in the order they
// were first annotated. A name annotated again keeps its place.
func (q *query) annotationNames() []string {
	var names []string
	for _, a := range q.annotations {
		if !slices.Contains(names, a.name) {
			names = append(names, a.name)
		}
	}
	return names
}

// hasAggregates reports whether any annotation holds an aggregate, which makes
// the query a GROUP BY query.
func (q *query) hasAggregates() bool {
	for _, a := range q.annotations {
		if a.expr.containsAggregate() {
			return true
		}
	}
	return false
}

// withValues returns a clone that projects the given keys instead of model
// rows.
func (q *query) withValues(keys []string) *query {
	cp := q.clone()
	// Values loads the keys it names, as Django's set_values clears the
	// deferred loading.
	cp.deferred, cp.only = nil, false
	cp.values = &valuesSpec{
		keys:      append([]string(nil), keys...),
		annotated: len(cp.annotationNames()),
		groups:    !cp.hasAggregates(),
	}
	for _, key := range keys {
		if slices.ContainsFunc(q.extra, func(e extraSelect) bool { return e.name == key }) {
			cp.values.extraKeys = append(cp.values.extraKeys, key)
		}
	}
	// The rows stay grouped by the keys of a Values that preceded the
	// aggregates. Without keys, that Values grouped by every field, as a
	// query without Values does.
	if prev := q.values; prev != nil && prev.groups && cp.hasAggregates() && len(prev.keys) > 0 {
		cp.values.groups = true
		cp.values.groupKeys = append(slices.Clone(prev.groupKeys), prev.keys...)
	}
	return cp
}

// forbiddenAlias matches what Django's FORBIDDEN_ALIAS_PATTERN refuses in the
// name of an annotation: quotation marks, brackets, semicolons, whitespace,
// control characters, hashes and SQL comments.
var forbiddenAlias = regexp.MustCompile(`['"\x60\][;\s\x00-\x1F\x{7F}-\x{9F}]|#|--|/\*|\*/`)

// checkAlias refuses a name that forbiddenAlias matches, as Django's
// Query.check_alias does.
func checkAlias(name string) error {
	if forbiddenAlias.MatchString(name) {
		return errors.New("orm: column aliases cannot contain whitespace characters, hashes, " +
			"control characters, quotation marks, semicolons, or SQL comments")
	}
	return nil
}

// parseAnnotations reads the arguments of Annotate and Aggregate: a string
// name followed by its Expr or a Cond, the boolean value of the condition,
// or a bare aggregate that takes Django's default alias "<key>__<function>".
// what names the arguments in an error: "annotations" or "aggregates".
// Annotations refuse a name that is also the default alias of a bare
// aggregate among them, as Django's annotate() does.
func parseAnnotations(args []any, what string) ([]annotation, error) {
	var out []annotation
	var named, defaults []string
	for i := 0; i < len(args); i++ {
		switch a := args[i].(type) {
		case string:
			if i+1 >= len(args) {
				return nil, fmt.Errorf("orm: annotation %q has no expression", a)
			}
			i++
			var e Expr
			switch v := args[i].(type) {
			case Expr:
				e = v
			case Cond:
				e = condExpr(v)
			default:
				return nil, fmt.Errorf("orm: annotation %q requires an orm.Expr, got %T", a, args[i])
			}
			if a == "" {
				return nil, errors.New("orm: an annotation name must not be empty")
			}
			if e.kind == exprFilteredRelation && strings.Contains(a, ".") {
				return nil, fmt.Errorf("orm: FilteredRelation doesn't support aliases with periods (got '%s')", a)
			}
			if err := checkAlias(a); err != nil {
				return nil, err
			}
			named = append(named, a)
			out = append(out, annotation{name: a, expr: e})
		case Expr:
			name, ok := a.defaultAlias()
			if !ok {
				return nil, errors.New("orm: complex " + what + " require an alias")
			}
			defaults = append(defaults, name)
			out = append(out, annotation{name: name, expr: a})
		default:
			return nil, fmt.Errorf("orm: annotations are names followed by an orm.Expr, got %T", args[i])
		}
	}
	if what == "annotations" {
		for _, name := range defaults {
			if slices.Contains(named, name) {
				return nil, fmt.Errorf("orm: the named annotation '%s' conflicts with the default name for another annotation", name)
			}
		}
	}
	return out, nil
}
