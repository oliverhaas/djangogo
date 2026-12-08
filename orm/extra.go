package orm

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Extra holds the SQL that QuerySet.Extra adds to a query, the arguments of
// Django's extra(). Each "?" outside a quoted string, a quoted identifier
// and a comment is a parameter, as in RawSQL.
//
// The SQL is not checked: never build it from user input. Pass the values
// as parameters instead.
type Extra struct {
	// Select adds a column of SQL under each name, Django's
	// extra(select=...). A name that an earlier Extra selected keeps its
	// place and takes the new SQL. The rows of the queryset carry the
	// values in AllAnnotated, before the annotations.
	Select []ExtraSelect
	// SelectParams are the values of the parameters of Select, in order:
	// each column takes as many as its SQL has.
	SelectParams []any
	// Where adds the conditions, each in parentheses and joined by AND, to
	// the WHERE clause, Django's extra(where=...).
	Where []string
	// Params are the values of the parameters of Where, in order.
	Params []any
	// Tables adds the tables to the FROM clause, Django's
	// extra(tables=...), unless the query reads the table already.
	Tables []string
	// OrderBy orders the rows, Django's extra(order_by=...): it replaces
	// the ordering of OrderBy and of the model. A later OrderBy adds to it,
	// as it adds to any ordering, and OrderBy without keys clears it. A term
	// is a field key, the name of a Select column or an annotation,
	// "table.column" for a column of a table as it is, "?" for a random
	// order, and "-" in front for descending.
	OrderBy []string
}

// ExtraSelect is one column of Extra.Select: the SQL of its value and the
// name the rows carry it under.
type ExtraSelect struct {
	Name string
	SQL  string
}

// extraSelect is a column of Extra.Select with the values of its
// parameters, Django's extra entry (sql, params).
type extraSelect struct {
	name   string
	sql    string
	params []any
}

// Extra returns a clone with the SQL of e added, Django's extra(). Use it
// as a last resort: Annotate with RawSQL selects SQL and Filter with a
// boolean RawSQL filters by it, and both work with the rest of the ORM.
//
//	qs.Extra(orm.Extra{
//		Select:       []orm.ExtraSelect{{Name: "is_recent", SQL: "pub_date > ?"}},
//		SelectParams: []any{cutoff},
//		OrderBy:      []string{"-is_recent", "headline"},
//	})
//
// A name of Select is not a field: Filter cannot read it, as in Django.
// Values and ValuesList without keys put the Select columns first, and
// with keys select only those they name.
func (qs *QuerySet[T]) Extra(e Extra) *QuerySet[T] {
	return &QuerySet[T]{q: qs.q.withExtra(e)}
}

// Extra returns a clone with the SQL of e added; see QuerySet.Extra. A
// Select column is in the rows when Values had no keys.
func (vs *ValuesQuerySet) Extra(e Extra) *ValuesQuerySet {
	return &ValuesQuerySet{q: vs.q.withExtra(e)}
}

// Extra returns a clone with the SQL of e added; see QuerySet.Extra. A
// Select column is in the rows when ValuesList had no keys.
func (vl *ValuesListQuerySet) Extra(e Extra) *ValuesListQuerySet {
	return &ValuesListQuerySet{q: vl.q.withExtra(e)}
}

// withExtra returns a clone with the SQL of e added, Django's add_extra.
//
//go:noinline
func (q *query) withExtra(e Extra) *query {
	cp := q.clone()
	if err := q.combinedErr("extra"); err != nil {
		cp.setErr(err)
		return cp
	}
	if q.sliced() {
		cp.setErr(errChangeSliced)
		return cp
	}
	if err := cp.addExtraSelect(e.Select, e.SelectParams); err != nil {
		cp.setErr(err)
		return cp
	}
	if len(e.Where) > 0 || len(e.Params) > 0 {
		if len(e.Where) == 0 {
			cp.setErr(errors.New("orm: Extra has Params but no Where"))
			return cp
		}
		sql := e.Where[0]
		if len(e.Where) > 1 {
			sql = "(" + strings.Join(e.Where, ") AND (") + ")"
		}
		cp.filters = append(cp.filters, Q(RawSQL(sql, e.Params...).Output(KindBool)))
	}
	for _, t := range e.Tables {
		if !slices.Contains(cp.extraTables, t) {
			cp.extraTables = append(cp.extraTables, t)
		}
	}
	if len(e.OrderBy) > 0 {
		cp.orders = parseOrderTerms(e.OrderBy)
		for i := range cp.orders {
			cp.orders[i].extra = true
		}
		cp.explicitOrder = true
	}
	return cp
}

// addExtraSelect adds the columns of Extra.Select, each with the next of
// params that its SQL has parameters for, as Django's add_extra pairs them,
// so that a later Extra that selects a name again replaces the column
// together with its values.
func (q *query) addExtraSelect(sel []ExtraSelect, params []any) error {
	next := 0
	for _, s := range sel {
		if err := checkAlias(s.Name); err != nil {
			return err
		}
		n := countParams(s.SQL)
		if next+n > len(params) {
			return fmt.Errorf("orm: Extra.Select %q has more parameters than SelectParams holds", s.Name)
		}
		col := extraSelect{name: s.Name, sql: s.SQL, params: slices.Clone(params[next : next+n])}
		next += n
		if i := slices.IndexFunc(q.extra, func(x extraSelect) bool { return x.name == s.Name }); i >= 0 {
			q.extra[i] = col
			continue
		}
		q.extra = append(q.extra, col)
	}
	if next != len(params) {
		return fmt.Errorf("orm: Extra has %d SelectParams and its Select %d parameters", len(params), next)
	}
	return nil
}

// countParams returns the number of parameters of the SQL text sql: each
// "?" outside a quoted string, a quoted identifier and a comment.
func countParams(sql string) int {
	n := 0
	replaceParams(sql, func(i int) string {
		n = i
		return "?"
	})
	return n
}

// resolveExtra resolves the Select columns of Extra, Django's
// extra_select, which are written as their SQL in parentheses.
func (c *compiler) resolveExtra() error {
	if len(c.q.extra) == 0 {
		return nil
	}
	c.extras = make(map[string]sqlNode, len(c.q.extra))
	for _, s := range c.q.extra {
		n := rawSQLNode{sql: s.sql, params: make([]sqlNode, len(s.params))}
		for i, p := range s.params {
			pn, err := c.funcParam(p)
			if err != nil {
				return err
			}
			n.params[i] = pn
		}
		c.extras[s.name] = n
		c.extraNames = append(c.extraNames, s.name)
	}
	return nil
}

// extraItems returns the Select columns of Extra as selected items, under
// their names.
func (c *compiler) extraItems() []selectItem {
	items := make([]selectItem, len(c.extraNames))
	for i, name := range c.extraNames {
		items[i] = selectItem{node: c.extras[name], alias: name}
	}
	return items
}

// extraOrderNode resolves the ordering term key of Extra.OrderBy that names
// a column of a table as it is, "table.column", Django's
// extra_order_by entry with a period: the table is quoted, the column not.
func (c *compiler) extraOrderNode(key string) sqlNode {
	table, column, _ := strings.Cut(key, ".")
	return rawNode{sql: c.d.Quote(table) + "." + column}
}

// renderExtraTables writes the tables of Extra.Tables that the FROM clause
// does not hold yet, each after a comma, as Django's get_from_clause.
func (c *compiler) renderExtraTables(w *sqlWriter) {
	for _, t := range c.q.extraTables {
		if t == c.q.model.Table() || slices.ContainsFunc(c.joins.joins, func(j *join) bool { return j.read && j.model.Table() == t }) {
			continue
		}
		w.write(", ")
		w.ident(t)
	}
}
