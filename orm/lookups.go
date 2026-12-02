package orm

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The lookups a filter key may end with.
const (
	lookupExact       = "exact"
	lookupIExact      = "iexact"
	lookupGt          = "gt"
	lookupGte         = "gte"
	lookupLt          = "lt"
	lookupLte         = "lte"
	lookupContains    = "contains"
	lookupIContains   = "icontains"
	lookupStartsWith  = "startswith"
	lookupIStartsWith = "istartswith"
	lookupEndsWith    = "endswith"
	lookupIEndsWith   = "iendswith"
	lookupIn          = "in"
	lookupRange       = "range"
	lookupIsNull      = "isnull"
	lookupRegex       = "regex"
	lookupIRegex      = "iregex"
	lookupExists      = "exists"
	// lookupExpr is a boolean expression used as a condition, such as
	// Exists: its lhs is the whole predicate.
	lookupExpr = "expr"
)

// comparisonOps maps the comparison lookups to their SQL operator.
var comparisonOps = map[string]string{
	lookupExact: "=",
	lookupGt:    ">",
	lookupGte:   ">=",
	lookupLt:    "<",
	lookupLte:   "<=",
}

// patternLookups holds the lookups that match text against a pattern. Their
// SQL differs between dialects; see LookupDialect.
var patternLookups = map[string]bool{
	lookupIExact:      true,
	lookupContains:    true,
	lookupIContains:   true,
	lookupStartsWith:  true,
	lookupIStartsWith: true,
	lookupEndsWith:    true,
	lookupIEndsWith:   true,
	lookupRegex:       true,
	lookupIRegex:      true,
}

// lookupNames lists every lookup the ORM implements.
var lookupNames = []string{
	lookupExact, lookupIExact, lookupGt, lookupGte, lookupLt, lookupLte,
	lookupContains, lookupIContains, lookupStartsWith, lookupIStartsWith,
	lookupEndsWith, lookupIEndsWith, lookupIn, lookupRange, lookupIsNull,
	lookupRegex, lookupIRegex,
}

// relationLookupNames lists the lookups of a key that ends on a relation,
// which compares the related primary key. They are the lookups Django
// registers on a ForeignKey.
var relationLookupNames = []string{
	lookupExact, lookupGt, lookupGte, lookupLt, lookupLte, lookupIn, lookupIsNull,
}

// knownLookup reports whether name is a lookup the ORM implements.
func knownLookup(name string) bool {
	return slices.Contains(lookupNames, name) || slices.Contains(jsonLookupNames, name)
}

// closeMatches returns up to three of the candidates that resemble word, best
// first, for a "perhaps you meant" hint. It ports Python's
// difflib.get_close_matches, which Django uses, so the hints are the same.
func closeMatches(word string, candidates []string) []string {
	const (
		cutoff = 0.6
		limit  = 3
	)
	type scored struct {
		ratio float64
		name  string
	}
	var found []scored
	for _, cand := range candidates {
		total := len(word) + len(cand)
		if total == 0 {
			continue
		}
		ratio := 2 * float64(matchingChars(cand, word)) / float64(total)
		if ratio >= cutoff {
			found = append(found, scored{ratio: ratio, name: cand})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].ratio != found[j].ratio {
			return found[i].ratio > found[j].ratio
		}
		return found[i].name > found[j].name
	})
	out := make([]string, 0, limit)
	for i := 0; i < len(found) && i < limit; i++ {
		out = append(out, found[i].name)
	}
	return out
}

// matchingChars counts the characters of a and b that lie in matching blocks,
// as difflib.SequenceMatcher finds them: the longest common substring first
// (the earliest in a, then in b), then the same on both sides of it.
func matchingChars(a, b string) int {
	if a == "" || b == "" {
		return 0
	}
	bestA, bestB, bestLen := 0, 0, 0
	prev := make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		for j := 1; j <= len(b); j++ {
			if a[i-1] != b[j-1] {
				continue
			}
			cur[j] = prev[j-1] + 1
			if cur[j] > bestLen {
				bestLen, bestA, bestB = cur[j], i-cur[j], j-cur[j]
			}
		}
		prev = cur
	}
	if bestLen == 0 {
		return 0
	}
	return bestLen + matchingChars(a[:bestA], b[:bestB]) + matchingChars(a[bestA+bestLen:], b[bestB+bestLen:])
}

// LookupDialect is an optional capability of a Dialect: the SQL of the text
// matching lookups (iexact, contains, icontains, startswith, istartswith,
// endswith, iendswith, regex, iregex), which is where SQLite and PostgreSQL
// differ. lhs is the rendered column or expression and rhs the placeholder of
// the pattern. internalType is the Django field class name of the column,
// such as "GenericIPAddressField", or "" when lhs is an expression; it is
// the internal_type of Django's lookup_cast. The pattern of every lookup but
// regex and iregex is a LIKE pattern in which the ORM has already escaped
// "%", "_", and "\" with a backslash.
//
// A dialect that does not implement the interface, or returns ok false, gets
// the portable form `lhs LIKE rhs ESCAPE '\'`. The regex lookups have no
// portable form and are an error on such a dialect.
type LookupDialect interface {
	LookupSQL(lookup, internalType, lhs, rhs string) (sql string, ok bool)
}

// parseLookup splits a filter key into the field path and the lookup. A key
// whose last part is not a lookup uses "exact".
func parseLookup(key string) (path, lookup string) {
	idx := strings.LastIndex(key, lookupSep)
	if idx < 0 || !knownLookup(key[idx+len(lookupSep):]) {
		return key, lookupExact
	}
	return key[:idx], key[idx+len(lookupSep):]
}

// escapeLike escapes the LIKE wildcards in s, so that the text matches
// literally under ESCAPE '\'. The backslash is escaped first.
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// predicate is one resolved comparison of a WHERE or HAVING clause.
type predicate struct {
	lookup string
	lhs    sqlNode
	// rhs holds the right-hand values: one for a comparison or pattern, two
	// for range, any number for in, and none for isnull.
	rhs []sqlNode
	// sub is the subquery of an "in" or "exact" lookup whose value is a
	// queryset.
	sub *selectStmt
	// flag is the operand of isnull: true tests IS NULL.
	flag bool
	// empty reports that the predicate can match no row: an "in" lookup with
	// no values, or a lookup against a queryset that is known to be empty.
	empty bool
	// full reports that the predicate matches every row: an lt or lte
	// comparison of an integer field with a value above the range of its
	// column, or a gt or gte one with a value below it.
	full bool
	// null reports that the values of an "in" lookup held a nil. The list
	// leaves it out, because NULL equals nothing.
	null bool
	// op is the operator of a lookup of a JSON value on PostgreSQL, such as
	// @> for contains, written between lhs and the one rhs.
	op string
}

// containsAggregate reports whether either side references an aggregate.
func (p *predicate) containsAggregate() bool {
	if p.lhs != nil && p.lhs.aggregate() {
		return true
	}
	for _, r := range p.rhs {
		if r.aggregate() {
			return true
		}
	}
	return false
}

// containsOver reports whether either side references a window.
func (p *predicate) containsOver() bool {
	if p.lhs != nil && containsOver(p.lhs) {
		return true
	}
	return slices.ContainsFunc(p.rhs, containsOver)
}

// render writes the predicate.
func (p *predicate) render(w *sqlWriter) {
	if p.empty {
		w.write("0 = 1")
		return
	}
	if p.full {
		w.write("1 = 1")
		return
	}
	if p.op != "" {
		p.lhs.render(w)
		w.write(" " + p.op + " ")
		p.rhs[0].render(w)
		return
	}
	if op, ok := comparisonOps[p.lookup]; ok {
		p.lhs.render(w)
		w.write(" " + op + " ")
		if p.sub != nil {
			w.write("(")
			p.sub.render(w)
			w.write(")")
			return
		}
		p.rhs[0].render(w)
		return
	}
	switch p.lookup {
	case lookupExists:
		w.write("EXISTS(")
		p.sub.render(w)
		w.write(")")
	case lookupExpr:
		p.lhs.render(w)
	case lookupIsNull:
		p.lhs.render(w)
		if p.flag {
			w.write(" IS NULL")
		} else {
			w.write(" IS NOT NULL")
		}
	case lookupIn:
		p.renderIn(w)
	case lookupRange:
		p.lhs.render(w)
		w.write(" BETWEEN ")
		p.rhs[0].render(w)
		w.write(" AND ")
		p.rhs[1].render(w)
	default:
		lhs := w.capture(func() { p.lhs.render(w) })
		rhs := w.capture(func() { p.rhs[0].render(w) })
		w.write(patternSQL(w.d, p.lookup, lookupInternalType(p.lhs), lhs, rhs))
	}
}

// renderIn writes an IN predicate.
func (p *predicate) renderIn(w *sqlWriter) {
	if p.sub != nil {
		p.lhs.render(w)
		w.write(" IN (")
		p.sub.render(w)
		w.write(")")
		return
	}
	p.lhs.render(w)
	w.write(" IN (")
	for i, r := range p.rhs {
		if i > 0 {
			w.write(", ")
		}
		r.render(w)
	}
	w.write(")")
}

// lookupInternalType returns the Django field class name of the column that
// n reads, Django's lhs.output_field.get_internal_type(), or "" when n is an
// expression.
func lookupInternalType(n sqlNode) string {
	if c, ok := n.(colNode); ok && c.field != nil {
		return c.field.InternalType()
	}
	return ""
}

// patternSQL returns the SQL of a pattern lookup for dialect d, falling back
// to the portable LIKE form.
func patternSQL(d Dialect, lookup, internalType, lhs, rhs string) string {
	if ld, ok := d.(LookupDialect); ok {
		if s, ok := ld.LookupSQL(lookup, internalType, lhs, rhs); ok {
			return s
		}
	}
	return lhs + ` LIKE ` + rhs + ` ESCAPE '\'`
}

// supportsRegex reports whether dialect d can render the regex lookups.
func supportsRegex(d Dialect) bool {
	ld, ok := d.(LookupDialect)
	if !ok {
		return false
	}
	_, ok = ld.LookupSQL(lookupRegex, "", "x", "y")
	return ok
}

// buildPredicate resolves the comparison of lhs with value under lookup. field
// is the model field behind lhs, or nil when lhs is an annotation.
// expectedModel, when non-nil, overrides the model type checked when value is
// a registered model instance.
func (c *compiler) buildPredicate(lookup string, lhs sqlNode, field *Field, value any, expectedModel *Model) (*predicate, error) {
	if jsonOperand(lhs, field) {
		if p, err := c.jsonPredicate(lookup, lhs, value); p != nil || err != nil {
			return p, err
		}
		if field == nil {
			field = jsonField
		}
	}
	p := &predicate{lookup: lookup, lhs: lhs}
	if lookup == lookupIsNull {
		b, ok := value.(bool)
		if !ok {
			return nil, errors.New("orm: the QuerySet value for an isnull lookup must be True or False")
		}
		p.flag = b
		return p, nil
	}
	if lookup == lookupIn {
		return p, c.buildIn(p, field, value, expectedModel)
	}
	if lookup == lookupRange {
		return p, c.buildRange(p, field, value, expectedModel)
	}
	if sq, ok := value.(AnyQuerySet); ok {
		if lookup != lookupExact {
			return nil, fmt.Errorf("orm: the %s lookup does not take a queryset", lookup)
		}
		if sq.subquery().limit != 1 {
			return nil, errors.New(
				"orm: the QuerySet value for an exact lookup must be limited to one result using slicing")
		}
		return p, c.setSubquery(p, sq.subquery(), "exact")
	}

	if patternLookups[lookup] {
		rhs, err := c.prepPatternValue(field, value, expectedModel)
		if err != nil {
			return nil, err
		}
		if rhs == nil {
			if lookup != lookupIExact {
				return nil, errors.New("orm: cannot use nil as a query value")
			}
			p.lookup, p.flag = lookupIsNull, true
			return p, nil
		}
		if (lookup == lookupRegex || lookup == lookupIRegex) && !supportsRegex(c.d) {
			return nil, fmt.Errorf("orm: the %s dialect does not support the %s lookup", c.d.Name(), lookup)
		}
		// A UUID stored without hyphens matches a pattern without them, as
		// Django's UUIDTextMixin strips them from the value.
		stripHyphens := field != nil && field.Kind == KindUUID && !hasNativeUUID(c.d) && lookup != lookupRegex && lookup != lookupIRegex
		param, ok := rhs.(paramNode)
		if !ok {
			p.empty = emptySubquery(rhs)
			if stripHyphens {
				rhs = callNode{fn: fnReplace, args: []sqlNode{rhs, paramNode{value: "-"}, paramNode{value: ""}}, typ: typeString}
			}
			p.rhs = []sqlNode{exprPattern(lookup, rhs)}
			return p, nil
		}
		text := fmt.Sprint(param.value)
		if stripHyphens {
			text = strings.ReplaceAll(text, "-", "")
		}
		p.rhs = []sqlNode{paramNode{value: likePattern(lookup, text)}}
		return p, nil
	}

	// A float rounds up against an integer field under lt and gte, so that
	// its fraction counts, as Django's IntegerFieldFloatRounding does.
	if field != nil && isIntegerKind(field.Kind) && (lookup == lookupLt || lookup == lookupGte) {
		switch f := value.(type) {
		case float64:
			value = math.Ceil(f)
		case float32:
			value = math.Ceil(float64(f))
		}
	}
	if field != nil && isIntegerKind(field.Kind) {
		switch integerBound(c.d, field, lookup, value) {
		case matchNone:
			p.empty = true
			return p, nil
		case matchAll:
			p.full = true
			return p, nil
		}
	}
	rhs, err := c.prepValue(field, value, expectedModel)
	if err != nil {
		return nil, err
	}
	if rhs == nil {
		// Comparing with NULL is never true in SQL, so "= nil" means IS NULL, as
		// Django turns exact=None into isnull=True.
		if lookup != lookupExact {
			return nil, errors.New("orm: cannot use nil as a query value")
		}
		p.lookup, p.flag = lookupIsNull, true
		return p, nil
	}
	p.rhs = []sqlNode{rhs}
	p.empty = emptySubquery(rhs)
	return p, nil
}

// integerBound tells what lookup on the integer field f matches when value
// lies outside the range of the column of f under the dialect d, so that the
// query does not compare with a value the column cannot hold: exact, gt and
// gte match no row above the range and lt and lte every row; below it exact,
// lt and lte match no row and gt and gte every row. It returns matchSome for
// a value within the range, for a value that is not an integer or the text of
// one, and for another lookup. It ports Django's IntegerFieldOverflow.
func integerBound(d Dialect, f *Field, lookup string, value any) matchKind {
	var below, above matchKind
	switch lookup {
	case lookupExact:
		below, above = matchNone, matchNone
	case lookupGt, lookupGte:
		below, above = matchAll, matchNone
	case lookupLt, lookupLte:
		below, above = matchNone, matchAll
	default:
		return matchSome
	}
	minVal, maxVal, _ := IntegerFieldRange(d, f)
	switch integerSide(value, minVal, maxVal) {
	case -1:
		return below
	case 1:
		return above
	}
	return matchSome
}

// integerSide returns -1 when value is an integer, or the text of one, below
// minVal, 1 when it is one above maxVal, and 0 otherwise.
func integerSide(value any, minVal, maxVal int64) int {
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return 0
		}
		rv = rv.Elem()
	}
	var n int64
	switch {
	case rv.CanInt():
		n = rv.Int()
	case rv.CanUint():
		u := rv.Uint()
		if u > math.MaxInt64 {
			return 1
		}
		n = int64(u)
	case rv.Kind() == reflect.String:
		text := strings.TrimSpace(rv.String())
		var err error
		n, err = strconv.ParseInt(text, 10, 64)
		if errors.Is(err, strconv.ErrRange) {
			if strings.HasPrefix(text, "-") {
				return -1
			}
			return 1
		}
		if err != nil {
			return 0
		}
	default:
		return 0
	}
	switch {
	case n < minVal:
		return -1
	case n > maxVal:
		return 1
	}
	return 0
}

// emptySubquery reports whether n is a Subquery that matches no row, which
// makes a comparison with it match no row, as Django's EmptyResultSet does.
func emptySubquery(n sqlNode) bool {
	sq, ok := n.(subqueryNode)
	return ok && sq.stmt == nil
}

// exprPattern returns the pattern of a pattern lookup whose value is the
// expression n, such as F("lastname"). It is the SQL counterpart of
// likePattern: the database escapes the LIKE wildcards of the value and adds
// the wildcards of the lookup, as Django's pattern_esc and pattern_ops do.
func exprPattern(lookup string, n sqlNode) sqlNode {
	switch lookup {
	case lookupRegex, lookupIRegex:
		return n
	case lookupContains, lookupIContains:
		return likeExprNode{inner: n, prefix: true, suffix: true}
	case lookupStartsWith, lookupIStartsWith:
		return likeExprNode{inner: n, suffix: true}
	case lookupEndsWith, lookupIEndsWith:
		return likeExprNode{inner: n, prefix: true}
	default:
		return likeExprNode{inner: n}
	}
}

// likePattern returns the bound pattern of a pattern lookup for the text s.
// A regular expression is passed through; every other lookup escapes the LIKE
// wildcards of s and adds its own.
func likePattern(lookup, s string) string {
	switch lookup {
	case lookupRegex, lookupIRegex:
		return s
	case lookupContains, lookupIContains:
		return "%" + escapeLike(s) + "%"
	case lookupStartsWith, lookupIStartsWith:
		return escapeLike(s) + "%"
	case lookupEndsWith, lookupIEndsWith:
		return "%" + escapeLike(s)
	default:
		return escapeLike(s)
	}
}

// buildIn fills p for an "in" lookup. value is a slice or array, whose nil
// elements are dropped since NULL is never equal to anything, or a queryset
// or Subquery, which becomes a subquery. Any other expression, such as an
// OuterRef, is the single value of the list, as Django's In wraps it in
// parentheses.
func (c *compiler) buildIn(p *predicate, field *Field, value any, expectedModel *Model) error {
	if sq, ok := value.(AnyQuerySet); ok {
		return c.setSubquery(p, relatedInSubquery(field, sq.subquery()), "'in'")
	}
	if e, ok := value.(Expr); ok && e.kind == exprSubquery && !e.exists && e.sub != nil {
		return c.setSubquery(p, e.sub, "'in'")
	}
	if e, ok := value.(*Expr); ok && e != nil && e.kind == exprSubquery && !e.exists && e.sub != nil {
		return c.setSubquery(p, e.sub, "'in'")
	}
	switch value.(type) {
	case Expr, *Expr:
		n, err := c.prepValue(field, value, expectedModel)
		if err != nil {
			return err
		}
		if n == nil {
			p.null = true
		} else {
			p.rhs = []sqlNode{n}
		}
		p.empty = n == nil
		return nil
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) {
		return fmt.Errorf("orm: in lookup requires a slice, got %T", value)
	}
	for i := range rv.Len() {
		n, err := c.prepValue(field, rv.Index(i).Interface(), expectedModel)
		if err != nil {
			return err
		}
		if n == nil {
			p.null = true
			continue
		}
		p.rhs = append(p.rhs, n)
	}
	p.empty = len(p.rhs) == 0
	return nil
}

// setSubquery makes the single column that sub selects the right-hand side of
// p. sub is a subquery of the query of c, whose fields its OuterRef reads.
// lookup names the lookup in the error for a queryset that selects several
// columns. A subquery that can match no row makes the predicate empty.
func (c *compiler) setSubquery(p *predicate, sub *query, lookup string) error {
	if sub.db != c.q.db {
		return errors.New("orm: subqueries aren't allowed across different databases")
	}
	stmt, _, err := sub.subselect(c, lookup)
	switch {
	case errors.Is(err, errEmptyResultSet):
		p.empty = true
	case err != nil:
		return err
	default:
		p.sub = stmt
	}
	return nil
}

// relatedInSubquery returns the query that an in lookup on field compares
// with, as Django's RelatedIn prepares a queryset: a model queryset of the
// target of a relation with the tag to_field= selects that field instead of
// the primary key. Any other query is returned as it is.
func relatedInSubquery(field *Field, sub *query) *query {
	if field == nil || field.Rel == nil || field.Rel.targetKey == nil || sub.values != nil {
		return sub
	}
	key := sub.model.relatedKeyOf(field.Rel)
	if !slices.Contains(sub.model.fields, key) {
		return sub
	}
	return sub.withValues([]string{key.Attr})
}

// buildRange fills p for a "range" lookup. value is a slice or array of the
// two inclusive bounds.
func (c *compiler) buildRange(p *predicate, field *Field, value any, expectedModel *Model) error {
	rv := reflect.ValueOf(value)
	if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) || rv.Len() != 2 {
		return fmt.Errorf("orm: range lookup requires a slice of two values, got %T", value)
	}
	for i := range 2 {
		n, err := c.prepValue(field, rv.Index(i).Interface(), expectedModel)
		if err != nil {
			return err
		}
		if n == nil {
			return errors.New("orm: cannot use nil as a query value")
		}
		p.rhs = append(p.rhs, n)
	}
	return nil
}

// prepValue turns a filter value into its SQL node: an Expr is resolved
// against the query, and any other value is bound as a parameter. It returns
// nil for a value that is SQL NULL. field is the field the value is compared
// with, or nil.
//
// A value may be a model instance or a pointer to one, which stands for its
// primary key, and an orm.FK[T], orm.O2O[T], or any other driver.Valuer, which
// stands for the value it yields.
func (c *compiler) prepValue(field *Field, value any, expectedModel *Model) (sqlNode, error) {
	switch e := value.(type) {
	case nil:
		return nil, nil
	case Expr:
		return c.resolveExpr(e)
	case *Expr:
		if e == nil {
			return nil, nil
		}
		return c.resolveExpr(*e)
	case Cond:
		return c.resolveExpr(condExpr(e))
	}
	v, err := plainValueForModel(c.q.db.Registry(), field, expectedModel, value)
	if err != nil || v == nil {
		return nil, err
	}
	bound, err := bindField(c.d, field, v)
	if err != nil || bound == nil {
		return nil, err
	}
	return paramNode{value: bound}, nil
}

// prepPatternValue resolves a right-hand value for a text pattern lookup
// without parsing fragments as full typed values (e.g. UUID substrings).
func (c *compiler) prepPatternValue(field *Field, value any, expectedModel *Model) (sqlNode, error) {
	switch e := value.(type) {
	case nil:
		return nil, nil
	case Expr:
		return c.resolveExpr(e)
	case *Expr:
		if e == nil {
			return nil, nil
		}
		return c.resolveExpr(*e)
	case Cond:
		return c.resolveExpr(condExpr(e))
	}
	v, err := plainValueForModel(c.q.db.Registry(), field, expectedModel, value)
	if err != nil || v == nil {
		return nil, err
	}
	return paramNode{value: v}, nil
}

// plainValue reduces a Go value to what the driver can bind: a nil pointer is
// NULL, a driver.Valuer is replaced by its value, and an instance of a
// registered model by its primary key, or by the value of the to_field= field
// of the relation field. field is the field the value is meant for, or nil;
// when it is a relation, an instance must be of its target model.
func plainValue(reg *Registry, field *Field, value any) (any, error) {
	return plainValueForModel(reg, field, nil, value)
}

// relLookupCompatible reports whether an instance of m can stand for a row
// of target in a related lookup, Django's check_rel_lookup_compatibility: m
// and target share their concrete model, as a proxy model and its concrete
// model do, or one is an ancestor of the other under multi-table
// inheritance, whose rows share the primary key. The models of two
// registries, such as those of two databases, are the same model when they
// describe the same Go type.
func relLookupCompatible(m, target *Model) bool {
	mc, tc := m.ConcreteModel(), target.ConcreteModel()
	return sameModel(mc, tc) ||
		slices.ContainsFunc(mc.Parents(), func(p *Model) bool { return sameModel(p, tc) }) ||
		slices.ContainsFunc(tc.Parents(), func(p *Model) bool { return sameModel(p, mc) })
}

// sameModel reports whether a and b describe the same model, in one
// registry or in two.
func sameModel(a, b *Model) bool { return a == b || a.goType != nil && a.goType == b.goType }

// plainValueForModel is plainValue with an optional expectedModel override
// (used for reverse relations and O2O primary-key filters).
func plainValueForModel(reg *Registry, field *Field, expectedModel *Model, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.Pointer && rv.IsNil() {
		return nil, nil
	}
	if keyed, ok := value.(interface{ Key() any }); ok {
		return keyed.Key(), nil
	}
	if valuer, ok := value.(driver.Valuer); ok {
		v, err := valuer.Value()
		if err != nil {
			return nil, fmt.Errorf("orm: query value %T: %w", value, err)
		}
		return v, nil
	}
	m, ok := reg.ModelOf(value)
	if !ok {
		return value, nil
	}
	want := expectedModel
	if want == nil && field != nil && field.Rel != nil && field.Rel.Target != nil {
		want = field.Rel.Target
	}
	if want != nil && !relLookupCompatible(m, want) {
		return nil, fmt.Errorf("orm: Cannot query \"%s\": Must be \"%s\" instance.", //nolint:revive,staticcheck // Django's message
			Label(m, value), want.Name())
	}
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	key, zero, err := extractModelPK(m, rv)
	if err != nil {
		return nil, err
	}
	if zero {
		return nil, errors.New("orm: model instances passed to related filters must be saved")
	}
	if field != nil && field.Rel != nil && field.Rel.targetKey != nil && m == field.Rel.Target {
		// The column of a relation with to_field= holds the value of
		// that field.
		key, _ = fieldKey(field.Rel.targetKey, rv)
	}
	return key, nil
}
