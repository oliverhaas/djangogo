package templates

import (
	"errors"
	"io"
	"reflect"

	"github.com/flosch/pongo2/v6"
)

// maxIncludeDepth bounds nested includes. A template that includes itself
// without end would otherwise exhaust the stack and take the process down.
const maxIncludeDepth = 100

// errIncludeDepth is the render error for includes nested deeper than
// maxIncludeDepth.
var errIncludeDepth = errors.New("templates: include: maximum include depth exceeded (a template that includes itself?)")

// errIncludeNoEngine is the render error for an include outside an Engine.
var errIncludeNoEngine = errors.New("templates: include: the template is not rendered by an Engine")

// includePair is one name=value pair of {% include ... with %}.
type includePair struct {
	name string
	expr pongo2.IEvaluator
}

// includeTagNode implements Django's {% include %}:
//
//	{% include "blog/_comment.html" %}
//	{% include template_name with comment=c only %}
//
// The name goes through the sources of the engine like any other template
// name. A variable may also hold a list of names, of which the first that
// exists is taken, or a Template.
type includeTagNode struct {
	start    *pongo2.Token
	nameExpr pongo2.IEvaluator
	with     []includePair
	only     bool
}

// Execute renders the named template with the current context (or, with
// "only", just the given pairs) and tells the render state about it.
func (n *includeTagNode) Execute(ctx *pongo2.ExecutionContext, w pongo2.TemplateWriter) *pongo2.Error {
	st := stateFrom(ctx)
	if st == nil || st.engine == nil {
		return ctx.OrigError(errIncludeNoEngine, n.start)
	}
	nameVal, perr := n.nameExpr.Evaluate(ctx)
	if perr != nil {
		return perr
	}
	if nameVal.IsString() {
		// A name from a variable may be relative to this template too.
		rel, err := relativeName(originName(n.start.Filename), nameVal.String(), false)
		if err != nil {
			return ctx.OrigError(err, n.start)
		}
		nameVal = pongo2.AsValue(rel)
	}
	t, err := includeTemplate(st, nameVal)
	if err != nil {
		return ctx.OrigError(err, n.start)
	}

	inc := make(pongo2.Context, len(ctx.Public)+len(ctx.Private)+len(n.with))
	if n.only {
		inc = internalContext(ctx, st)
	} else {
		inc.Update(ctx.Public)
		inc.Update(ctx.Private)
	}
	for _, pair := range n.with {
		val, verr := pair.expr.Evaluate(ctx)
		if verr != nil {
			return verr
		}
		inc[pair.name] = val
	}

	prevInclude := st.include
	st.include = n
	err = renderIncluded(st, t, inc, w)
	st.include = prevInclude
	if err != nil {
		var inner *pongo2.Error
		if errors.As(err, &inner) {
			return inner
		}
		return ctx.OrigError(err, n.start)
	}
	return nil
}

// internalContext returns a new context with only the internal keys of
// ctx, so that tags in a template rendered with it still find the engine
// and the resolver.
func internalContext(ctx *pongo2.ExecutionContext, st *renderState) pongo2.Context {
	inc := pongo2.Context{stateContextKey: st}
	if r, ok := ctx.Public[resolverContextKey]; ok {
		inc[resolverContextKey] = r
	}
	return inc
}

// includeTemplate returns the template that the value v of {% include %}
// stands for: v itself when it is a Template, else the first template of the
// names of v, see includeNames.
func includeTemplate(st *renderState, v *pongo2.Value) (*Template, error) {
	if t, ok := v.Interface().(*Template); ok && t != nil {
		return t, nil
	}
	name, tpl, err := st.engine.loadFirst(includeNames(v))
	if err != nil {
		return nil, err
	}
	return &Template{engine: st.engine, name: name, tpl: tpl}, nil
}

// renderIncluded renders t with the context inc into w, as a template that
// the current template includes, and tells the render state about it.
func renderIncluded(st *renderState, t *Template, inc pongo2.Context, w io.Writer) error {
	if st.recording && recordable(t.name) {
		st.included = append(st.included, Rendered{Name: t.name, Context: visibleContext(inc)})
		for _, parent := range t.engine.loader.chain(t.name) {
			if recordable(parent) {
				st.included = append(st.included, Rendered{Name: parent, Context: visibleContext(inc)})
			}
		}
	}
	if st.depth >= maxIncludeDepth {
		return errIncludeDepth
	}
	st.depth++
	saved, savedCurrent, savedSource := st.tagState, st.current, st.source
	st.tagState, st.current = nil, t.name
	if t.name == "" {
		// A {% extends %} with a variable renders a variant of the source.
		st.source = t.source
	}
	err := t.tpl.ExecuteWriter(inc, w)
	st.tagState, st.current, st.source = saved, savedCurrent, savedSource
	st.depth--
	return err
}

// includeNames returns the template names a value of {% include %} stands
// for: the string itself, the strings of a list, none for a missing value.
func includeNames(v *pongo2.Value) []string {
	if v.IsNil() {
		return nil
	}
	rv := reflect.ValueOf(v.Interface())
	if rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) {
		names := make([]string, 0, rv.Len())
		for i := range rv.Len() {
			names = append(names, pongo2.AsValue(rv.Index(i).Interface()).String())
		}
		return names
	}
	return []string{v.String()}
}

// visibleContext copies an include context for the recorder, without the
// internal keys and with template values unwrapped. numberFunc is internal:
// it serves the rewrite.
func visibleContext(inc pongo2.Context) map[string]any {
	out := make(map[string]any, len(inc))
	for k, v := range inc {
		if k == stateContextKey || k == resolverContextKey || k == "pongo2" || k == numberFunc {
			continue
		}
		if pv, ok := v.(*pongo2.Value); ok {
			v = pv.Interface()
		}
		out[k] = v
	}
	return out
}

// includeTagParser parses {% include name [with a=b ...] [only] %}.
func includeTagParser(_ *pongo2.Parser, start *pongo2.Token, args *pongo2.Parser) (pongo2.INodeTag, *pongo2.Error) {
	if args.Remaining() == 0 {
		return nil, args.Error(
			"'include' tag takes at least one argument: the name of the template to be included.", start)
	}
	nameExpr, err := args.ParseExpression()
	if err != nil {
		return nil, err
	}
	node := &includeTagNode{start: start, nameExpr: nameExpr}
	seenWith := false
	for args.Remaining() > 0 {
		switch {
		case args.Match(pongo2.TokenIdentifier, "with") != nil:
			if seenWith {
				return nil, args.Error("The 'with' option was specified more than once.", start)
			}
			seenWith = true
			for {
				key := args.PeekType(pongo2.TokenIdentifier)
				if key == nil || args.PeekN(1, pongo2.TokenSymbol, "=") == nil {
					break
				}
				args.ConsumeN(2)
				expr, verr := args.ParseExpression()
				if verr != nil {
					return nil, verr
				}
				node.with = append(node.with, includePair{name: key.Val, expr: expr})
			}
			if len(node.with) == 0 {
				return nil, args.Error("\"with\" in 'include' tag needs at least one keyword argument.", start)
			}
		case args.Match(pongo2.TokenIdentifier, "only") != nil:
			if node.only {
				return nil, args.Error("The 'only' option was specified more than once.", start)
			}
			node.only = true
		default:
			return nil, args.Error("Unknown argument for 'include' tag: '"+args.Current().Val+"'.", start)
		}
	}
	return node, nil
}
