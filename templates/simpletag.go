package templates

import (
	"fmt"
	"slices"
	"strings"

	"github.com/flosch/pongo2/v6"
)

// Signature declares the parameters of a simple tag, what Django reads from
// the signature of the Python function. The template passes a parameter by
// position or as name=value.
type Signature struct {
	// Params are the positional parameters.
	Params []string
	// Defaults are the default values of the last len(Defaults) Params.
	Defaults []any
	// VarArgs takes positional arguments after Params, Python's *args.
	VarArgs bool
	// KwOnly are the parameters that the template passes only as
	// name=value.
	KwOnly []string
	// KwOnlyDefaults are the default values of KwOnly parameters by name.
	KwOnlyDefaults map[string]any
	// VarKw takes name=value arguments that are not parameters, Python's
	// **kwargs.
	VarKw bool
}

// Args are the arguments of a call of a simple tag.
type Args struct {
	named map[string]any
	rest  []any
	extra []KeywordArg
}

// KeywordArg is a name=value argument.
type KeywordArg struct {
	Name  string
	Value any
}

// Get returns the value of the parameter name: the argument of the
// template, or else the default of the Signature.
func (a *Args) Get(name string) any { return a.named[name] }

// Rest returns the positional arguments after the Params of the
// Signature, which VarArgs allows.
func (a *Args) Rest() []any { return a.rest }

// Extra returns the name=value arguments that are not parameters of the
// Signature, which VarKw allows, in the order of the template.
func (a *Args) Extra() []KeywordArg { return a.extra }

// SimpleTagFunc is a simple tag. It returns the value of the tag.
type SimpleTagFunc func(c *TagContext, args *Args) (any, error)

// SimpleTag adds the tag name, Django's Library.simple_tag. The template
// passes the arguments of sig, and fn returns the value of the tag:
//
//	{% name arg1 arg2 key=value %}
//	{% name arg1 arg2 key=value as variable %}
//
// The tag writes the value, escaped when autoescaping is on and the value
// is not safe HTML, or with "as variable" stores it in the context.
func (l *Library) SimpleTag(name string, sig Signature, fn SimpleTagFunc) {
	l.tags[name] = func(p *TagParser) (TagFunc, error) {
		call, target, err := parseSimpleTag(p, sig, true)
		if err != nil {
			return nil, err
		}
		return func(c *TagContext) (string, error) {
			return call.run(c, target, func(args *Args) (any, error) { return fn(c, args) })
		}, nil
	}
}

// SimpleBlockTagFunc is a simple block tag. content is the rendered body
// of the tag, HTML ready to write. It returns the value of the tag.
type SimpleBlockTagFunc func(c *TagContext, content string, args *Args) (any, error)

// SimpleBlockTag adds the block tag name, Django's
// Library.simple_block_tag. It is a simple tag with a body up to the end
// tag, {% end<name> %} when end is empty:
//
//	{% name arg1 key=value %}body{% endname %}
//	{% name arg1 key=value as variable %}body{% endname %}
//
// fn gets the rendered body as content. The tag writes the value or stores
// it as SimpleTag does.
func (l *Library) SimpleBlockTag(name, end string, sig Signature, fn SimpleBlockTagFunc) {
	if end == "" {
		end = "end" + name
	}
	l.tags[name] = func(p *TagParser) (TagFunc, error) {
		body, _, err := p.ParseBlock(end)
		if err != nil {
			return nil, err
		}
		call, target, err := parseSimpleTag(p, sig, true)
		if err != nil {
			return nil, err
		}
		return func(c *TagContext) (string, error) {
			content, err := c.Render(body)
			if err != nil {
				return "", err
			}
			return call.run(c, target, func(args *Args) (any, error) { return fn(c, content, args) })
		}, nil
	}
}

// InclusionTagFunc is an inclusion tag. It returns the context of the
// template of the tag.
type InclusionTagFunc func(c *TagContext, args *Args) (map[string]any, error)

// InclusionTag adds the tag name, Django's Library.inclusion_tag. The
// template passes the arguments of sig as to a simple tag, and the tag
// renders the template named template with the context that fn returns:
//
//	{% name arg1 key=value %}
//
// The context holds the csrf_token of the template that uses the tag, so
// that {% csrf_token %} works in a form of the template, and nothing else.
func (l *Library) InclusionTag(name, template string, sig Signature, fn InclusionTagFunc) {
	l.inclusionTag(name, template, nil, sig, fn)
}

// InclusionTagTemplate adds the tag name as InclusionTag does, but the tag
// renders the compiled template t, as Django's Library.inclusion_tag takes a
// Template. t may come from another engine. It must not be nil.
func (l *Library) InclusionTagTemplate(name string, t *Template, sig Signature, fn InclusionTagFunc) {
	l.inclusionTag(name, "", t, sig, fn)
}

// inclusionTag adds the inclusion tag name, which renders t, or the template
// named template when t is nil.
func (l *Library) inclusionTag(name, template string, t *Template, sig Signature, fn InclusionTagFunc) {
	l.tags[name] = func(p *TagParser) (TagFunc, error) {
		call, _, err := parseSimpleTag(p, sig, false)
		if err != nil {
			return nil, err
		}
		return func(c *TagContext) (string, error) {
			args, err := call.resolve(c)
			if err != nil {
				return "", err
			}
			values, err := fn(c, args)
			if err != nil {
				return "", err
			}
			return c.include(template, t, values)
		}, nil
	}
}

// include renders t, or the template name when t is nil, with values as the
// context, Django's InclusionNode.render.
func (c *TagContext) include(name string, t *Template, values map[string]any) (string, error) {
	st := stateFrom(c.ctx)
	if st == nil || st.engine == nil {
		return "", errIncludeNoEngine
	}
	if t == nil {
		name, tpl, err := st.engine.loadFirst([]string{name})
		if err != nil {
			return "", err
		}
		t = &Template{engine: st.engine, name: name, tpl: tpl}
	}
	inc := internalContext(c.ctx, st)
	conv := converter{lookup: st.engine.modelLookup(), zone: &st.zone}
	for k, v := range values {
		inc[k] = conv.value(v, 0)
	}
	if token, ok := c.Get("csrf_token"); ok && token != nil {
		inc["csrf_token"] = token
	}
	var out strings.Builder
	if err := renderIncluded(st, t, inc, &out); err != nil {
		return "", err
	}
	return out.String(), nil
}

// tagCall holds the compiled arguments of a simple tag.
type tagCall struct {
	sig    Signature
	args   []*Expr
	kwargs []string
	values map[string]*Expr
}

// parseSimpleTag compiles the arguments of a simple tag, Django's
// parse_bits, and with as the trailing "as variable".
func parseSimpleTag(p *TagParser, sig Signature, as bool) (*tagCall, string, error) {
	call := &tagCall{sig: sig, values: map[string]*Expr{}}
	unhandled := slices.Clone(sig.Params)
	var unhandledKw []string
	for _, kw := range sig.KwOnly {
		if _, ok := sig.KwOnlyDefaults[kw]; !ok {
			unhandledKw = append(unhandledKw, kw)
		}
	}
	target := ""
	for p.Remaining() > 0 {
		if as && p.Remaining() == 2 && p.args.Peek(pongo2.TokenKeyword, "as") != nil &&
			p.args.PeekTypeN(1, pongo2.TokenIdentifier) != nil {
			p.args.Consume()
			target = p.args.Current().Val
			p.args.Consume()
			break
		}
		if key := p.args.PeekType(pongo2.TokenIdentifier); key != nil && p.args.PeekN(1, pongo2.TokenSymbol, "=") != nil {
			p.args.ConsumeN(2)
			name := key.Val
			if !slices.Contains(sig.Params, name) && !slices.Contains(sig.KwOnly, name) && !sig.VarKw {
				return nil, "", p.Errorf("'%s' received unexpected keyword argument '%s'", p.name, name)
			}
			if _, ok := call.values[name]; ok {
				return nil, "", p.Errorf("'%s' received multiple values for keyword argument '%s'", p.name, name)
			}
			value, err := p.Expr()
			if err != nil {
				return nil, "", err
			}
			call.values[name] = value
			call.kwargs = append(call.kwargs, name)
			unhandled = slices.DeleteFunc(unhandled, func(s string) bool { return s == name })
			unhandledKw = slices.DeleteFunc(unhandledKw, func(s string) bool { return s == name })
			continue
		}
		if len(call.kwargs) > 0 {
			return nil, "", p.Errorf("'%s' received some positional argument(s) after some keyword argument(s)", p.name)
		}
		value, err := p.Expr()
		if err != nil {
			return nil, "", err
		}
		call.args = append(call.args, value)
		if len(unhandled) > 0 {
			unhandled = unhandled[1:]
		} else if !sig.VarArgs {
			return nil, "", p.Errorf("'%s' received too many positional arguments", p.name)
		}
	}
	missing := slices.Concat(unhandled[:max(0, len(unhandled)-len(sig.Defaults))], unhandledKw)
	if len(missing) > 0 {
		quoted := make([]string, len(missing))
		for i, m := range missing {
			quoted[i] = "'" + m + "'"
		}
		return nil, "", p.Errorf("'%s' did not receive value(s) for the argument(s): %s", p.name, strings.Join(quoted, ", "))
	}
	return call, target, nil
}

// run computes the arguments, calls fn with them and writes the value,
// or stores it as the variable target when target is not empty.
func (t *tagCall) run(c *TagContext, target string, fn func(*Args) (any, error)) (string, error) {
	args, err := t.resolve(c)
	if err != nil {
		return "", err
	}
	out, err := fn(args)
	if err != nil {
		return "", err
	}
	if target != "" {
		c.Set(target, out)
		return "", nil
	}
	return c.output(out)
}

// resolve computes the arguments of a call.
func (t *tagCall) resolve(c *TagContext) (*Args, error) {
	args := &Args{named: map[string]any{}}
	first := len(t.sig.Params) - len(t.sig.Defaults)
	for i, d := range t.sig.Defaults {
		args.named[t.sig.Params[first+i]] = d
	}
	for name, d := range t.sig.KwOnlyDefaults {
		args.named[name] = d
	}
	for i, e := range t.args {
		v, err := c.Eval(e)
		if err != nil {
			return nil, err
		}
		if i < len(t.sig.Params) {
			args.named[t.sig.Params[i]] = v
		} else {
			args.rest = append(args.rest, v)
		}
	}
	for _, name := range t.kwargs {
		v, err := c.Eval(t.values[name])
		if err != nil {
			return nil, err
		}
		if slices.Contains(t.sig.Params, name) || slices.Contains(t.sig.KwOnly, name) {
			args.named[name] = v
		} else {
			args.extra = append(args.extra, KeywordArg{Name: name, Value: v})
		}
	}
	return args, nil
}

// output returns the text of v as {{ v }} writes it at the tag.
func (c *TagContext) output(v any) (string, error) {
	val, ok := v.(*pongo2.Value)
	if !ok {
		val = pongo2.AsValue(v)
	}
	var b strings.Builder
	if err := writeOutput(c.ctx, &b, val); err != nil {
		return "", fmt.Errorf("templates: %w", err)
	}
	return b.String(), nil
}
