package orm

import (
	"fmt"
	"regexp"
	"strings"
)

// fnFunc marks the exprCall of Func, whose value is the name of the SQL
// function.
const fnFunc = "func"

// funcName matches the name of the SQL function of Func: an identifier,
// with an optional schema.
var funcName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)

// Func calls the SQL function name with args, Django's Func with its
// function set, for a function that has no constructor of its own. Each
// argument is a field key or an Expr; pass Value("text") for a literal:
//
//	Annotate("tagline", orm.Func("COALESCE", "motto", "ticker_name", orm.Value("No Tag")))
//
// The value has the common type of the arguments. Output gives it another
// kind, Django's output_field:
//
//	orm.Func("jsonb_path_query", "data", orm.Value("$.key[*]")).Output(orm.KindJSON)
//
// A text Value is bound without a type, as Django binds it, so the database
// reads it as the type the function takes, such as the jsonpath above. Mark
// a function that returns a set of rows with SetReturning. The name is an
// SQL identifier with an optional schema, such as "public.my_func"; another
// name fails the query.
func Func(name string, args ...any) Expr {
	e := Expr{kind: exprCall, fn: fnFunc, value: name, args: make([]Expr, len(args))}
	for i, a := range args {
		e.args[i] = fieldOrExpr(a)
	}
	if !funcName.MatchString(name) {
		e.err = fmt.Errorf("orm: invalid function name %q", name)
	}
	return e
}

// SetReturning marks a Func that returns a set of rows, such as
// jsonb_path_query, Django's set_returning. Count and Aggregate then count
// the rows of the query with the function, through a subquery, and do not
// leave the function out of that subquery:
//
//	qs.Annotate("element", orm.Func("jsonb_path_query", "data", orm.Value("$.key[*]")).SetReturning())
//
// On any other expression the query fails.
func (e Expr) SetReturning() Expr {
	e.setReturning = true
	return e
}

// RawSQL is the SQL text sql as an expression, Django's RawSQL, written in
// parentheses. Each "?" of sql outside a quoted string, a quoted identifier
// and a comment is a parameter, bound to the next value of params:
//
//	Annotate("is_big", orm.RawSQL("num_employees > ?", 100).Output(orm.KindBool))
//
// The value is read as the driver returns it, with an integer as an int64.
// Output gives it a kind, Django's output_field, and with that the Go type
// it is read as. sql names the columns of the tables of the query. A column
// of a model that the model of the query inherits from by multi-table
// inheritance joins that model's table, as in Django.
//
// The SQL is not checked: never build it from user input. Pass the values
// as params instead.
func RawSQL(sql string, params ...any) Expr {
	return Expr{kind: exprRawSQL, key: sql, value: params}
}

// rawSQLNode is the text of RawSQL with its parameters.
type rawSQLNode struct {
	sql    string
	params []sqlNode
	typ    valueType
}

// render writes the text in parentheses, with each "?" replaced by the
// placeholder of its parameter.
func (n rawSQLNode) render(w *sqlWriter) {
	w.write("(")
	w.write(replaceParams(n.sql, func(i int) string {
		return w.capture(func() { n.params[i-1].render(w) })
	}))
	w.write(")")
}

// vtype is the type of Output, or typeUnknown.
func (n rawSQLNode) vtype() valueType { return n.typ }

// aggregate is false: Django's RawSQL never holds an aggregate.
func (rawSQLNode) aggregate() bool { return false }

// funcParam binds the literal v of Func or RawSQL. Text is bound without a
// type, so the database gives it the type the SQL around it takes, as
// Django binds it. Other values keep the type of their Go value.
func (c *compiler) funcParam(v any) (sqlNode, error) {
	if s, ok := v.(string); ok {
		return paramNode{value: s}, nil
	}
	return c.resolveExpr(Value(v))
}

// resolveFunc binds a Func: each argument, a text Value without a type,
// and the call, whose type is that of Output or the common type of the
// arguments.
func (c *compiler) resolveFunc(e Expr) (sqlNode, error) {
	args := make([]sqlNode, len(e.args))
	for i, a := range e.args {
		var n sqlNode
		var err error
		if a.kind == exprValue && a.err == nil {
			n, err = c.funcParam(a.value)
		} else {
			n, err = c.resolveExpr(a)
		}
		if err != nil {
			return nil, err
		}
		args[i] = n
	}
	name, _ := e.value.(string)
	n := callNode{fn: name, args: args}
	if e.hasOutput {
		n.typ = fieldValueType(&Field{Kind: e.output})
	}
	return n, nil
}

// resolveRawSQL binds a RawSQL. It joins the table of each ancestor of the
// model of the query, under multi-table inheritance, whose columns the SQL
// names, as Django's RawSQL.resolve_expression does: the first local field
// whose column is in the text, compared without case, is resolved.
func (c *compiler) resolveRawSQL(e Expr) (sqlNode, error) {
	params, _ := e.value.([]any)
	count := 0
	replaceParams(e.key, func(i int) string {
		count = i
		return "?"
	})
	if count != len(params) {
		return nil, fmt.Errorf("orm: RawSQL %q has %d parameters and gets %d values", e.key, count, len(params))
	}
	sql := strings.ToLower(e.key)
	for _, parent := range c.q.model.Parents() {
		for _, f := range parent.LocalFields() {
			if f.Column == "" || !strings.Contains(sql, strings.ToLower(f.Column)) {
				continue
			}
			if _, err := c.resolveExpr(F(f.Attr)); err != nil {
				return nil, err
			}
			break
		}
	}
	n := rawSQLNode{sql: e.key, params: make([]sqlNode, len(params))}
	for i, p := range params {
		pn, err := c.funcParam(p)
		if err != nil {
			return nil, err
		}
		n.params[i] = pn
	}
	if e.hasOutput {
		n.typ = fieldValueType(&Field{Kind: e.output})
	}
	return n, nil
}
