package orm

import (
	"context"
	"slices"
	"strings"
)

// LockOption configures the row lock of QuerySet.SelectForUpdate, as the
// arguments of Django's select_for_update.
type LockOption func(*lockConfig)

// lockConfig holds the options of SelectForUpdate.
type lockConfig struct {
	noWait     bool
	skipLocked bool
	noKey      bool
	// of are the names of LockOf: "self" or the path of a relation of
	// SelectRelated or of a parent link.
	of []string
}

// NoWait makes a query that finds a row locked by another transaction fail
// at once instead of waiting for the lock (FOR UPDATE NOWAIT), as Django's
// select_for_update(nowait=True). It cannot be combined with SkipLocked.
func NoWait() LockOption { return func(c *lockConfig) { c.noWait = true } }

// SkipLocked leaves out the rows that another transaction has locked (FOR
// UPDATE SKIP LOCKED), as Django's select_for_update(skip_locked=True). It
// cannot be combined with NoWait.
func SkipLocked() LockOption { return func(c *lockConfig) { c.skipLocked = true } }

// NoKey takes the weaker lock that still lets other transactions insert
// rows whose foreign key references the locked rows (FOR NO KEY UPDATE), as
// Django's select_for_update(no_key=True).
func NoKey() LockOption { return func(c *lockConfig) { c.noKey = true } }

// LockOf locks only the rows of the named tables (FOR UPDATE OF), as
// Django's select_for_update(of=...). A name is "self" for the model of the
// query, the path of a relation that SelectRelated follows, such as
// "author" or "author__publisher", or the path of a parent link under
// multi-table inheritance, such as "place_ptr". Without LockOf the query
// locks the rows of every table it reads. A query of rows reports a name
// that it does not follow with an error matched by ErrFieldError.
//
// PostgreSQL does not lock the nullable side of an outer join, so a reverse
// one-to-one relation needs a filter that excludes NULL:
//
//	orm.Query[Person](db).SelectRelated("profile").Exclude("profile", nil).
//		SelectForUpdate(orm.LockOf("self", "profile"))
func LockOf(names ...string) LockOption {
	return func(c *lockConfig) { c.of = slices.Clone(names) }
}

// lockErr returns the error of a query that locks its rows outside a
// transaction on a dialect with row locks, as Django's
// SQLCompiler.as_sql refuses it. The lock would end with the statement.
func (q *query) lockErr(ctx context.Context) error {
	if q.forUpdate && dialectFeatures(q.db.Dialect()).SelectForUpdate && q.db.txState(ctx) == nil {
		return &transactionError{msg: "orm: select_for_update cannot be used outside of a transaction."}
	}
	return nil
}

// lockNode is a table that LockOf can name: the table of the query ("self"),
// the table of a relation that SelectRelated follows, or the table of the
// parent model of one of them under multi-table inheritance.
type lockNode struct {
	// path is the name of the node in LockOf, empty for "self".
	path  string
	model *Model
	// join is the table of the node, nil for the table of a parent that the
	// query has not joined yet.
	join *join
	// child is the node whose parent model the node is, nil for the others.
	child *lockNode
	// related are the nodes of the relations that SelectRelated follows
	// from the node, and up the nodes of the parent models once they are
	// built.
	related []*lockNode
	up      []*lockNode
	built   bool
}

// sub returns the path of the node that name names below n.
func (n *lockNode) sub(name string) string {
	if n.path == "" {
		return name
	}
	return n.path + lookupSep + name
}

// parents returns the nodes of the parent models of n under multi-table
// inheritance, named after the parent links, in the order of the parents.
func (n *lockNode) parents() []*lockNode {
	if !n.built {
		n.built = true
		for _, p := range n.model.mtiParents {
			if !p.unbound {
				n.up = append(n.up, &lockNode{path: n.sub(p.link.Attr), model: p.link.Rel.Target, child: n})
			}
		}
	}
	return n.up
}

// next returns the node that name names below n: a relation of
// SelectRelated, or else a parent link, as Django looks them up. It returns
// nil for any other name.
func (n *lockNode) next(name string) *lockNode {
	for _, r := range n.related {
		if r.path == n.sub(name) {
			return r
		}
	}
	for _, p := range n.parents() {
		if p.path == n.sub(name) {
			return p
		}
	}
	return nil
}

// choices returns the paths LockOf accepts in breadth-first order, the
// parents of each node before its relations, as Django lists them.
func (n *lockNode) choices() []string {
	var out []string
	queue := []*lockNode{n}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.path == "" {
			out = append(out, "self")
		} else {
			out = append(out, cur.path)
		}
		queue = append(queue, cur.parents()...)
		queue = append(queue, cur.related...)
	}
	return out
}

// lockTree returns the node of the table of the query with the nodes of
// the relations of rels below it.
func (c *compiler) lockTree(rels []relPlan) *lockNode {
	root := &lockNode{model: c.q.model, join: c.joins.base}
	nodes := make([]*lockNode, len(rels))
	for i, r := range rels {
		owner := root
		if r.parent >= 0 {
			owner = nodes[r.parent]
		}
		var name string
		switch {
		case r.filtered != nil:
			name = r.filtered.name
		case r.rev != nil:
			name = r.rev.Name
		default:
			name = r.field.Attr
		}
		nodes[i] = &lockNode{path: owner.sub(name), model: r.join.model, join: r.join}
		owner.related = append(owner.related, nodes[i])
	}
	return root
}

// lockJoin returns the join of the table of n. The table of a parent that
// the query does not read yet, because it reads the primary key of the
// parent from the parent link, is joined.
func (c *compiler) lockJoin(n *lockNode) *join {
	if n.join == nil {
		from := c.lockJoin(n.child)
		hops, _ := ancestorHops(n.child.model, n.model)
		joins := c.joins.follow(from, hops, true, c.reuse)
		c.used = append(c.used, joins...)
		n.join = joins[len(joins)-1]
	}
	return n.join
}

// lockTables returns the aliases of the tables that LockOf names, Django's
// get_select_for_update_of_arguments, or nil when the query does not lock,
// has no LockOf, or the dialect has no row locks. rels are the relations
// of SelectRelated that the query loads, nil for a query of values or a
// subquery. A name that names no table of the query is a FieldError.
func (c *compiler) lockTables(rels []relPlan) ([]string, error) {
	q := c.q
	if !q.forUpdate || len(q.lock.of) == 0 || !dialectFeatures(c.d).SelectForUpdate {
		return nil, nil
	}
	root := c.lockTree(rels)
	var aliases, invalid []string
	for _, name := range q.lock.of {
		n := root
		if name != "self" {
			for part := range strings.SplitSeq(name, lookupSep) {
				if n = n.next(part); n == nil {
					break
				}
			}
		}
		if n == nil {
			invalid = append(invalid, name)
			continue
		}
		if alias := c.lockJoin(n).alias; !slices.Contains(aliases, alias) {
			aliases = append(aliases, alias)
		}
	}
	if len(invalid) > 0 {
		return nil, &FieldError{
			Model: q.model.Name(),
			Message: "invalid field name(s) given in select_for_update(of=(...)): " +
				strings.Join(invalid, ", ") + ". Only relational fields followed in the query are allowed. " +
				"Choices are: " + strings.Join(root.choices(), ", ") + ".",
		}
	}
	return aliases, nil
}

// renderLock writes the locking clause of the statement, such as
// " FOR NO KEY UPDATE OF "a", "b" SKIP LOCKED".
func (s *selectStmt) renderLock(w *sqlWriter) {
	w.write(" FOR ")
	if s.lock.noKey {
		w.write("NO KEY ")
	}
	w.write("UPDATE")
	for i, alias := range s.lockOf {
		if i == 0 {
			w.write(" OF ")
		} else {
			w.write(", ")
		}
		w.ident(alias)
	}
	if s.lock.noWait {
		w.write(" NOWAIT")
	}
	if s.lock.skipLocked {
		w.write(" SKIP LOCKED")
	}
}
