package templates

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/flosch/pongo2/v6"
)

// Library is a set of custom filters and tags, Django's template.Library.
// Register makes them available in every template:
//
//	lib := templates.NewLibrary()
//	lib.Filter("trim", trim, templates.StringFilter())
//	lib.Tag("current_time", parseCurrentTime)
//	restore := templates.Register(lib)
//
// A template does not need {% load %} for them; {% load name %} has no
// effect.
type Library struct {
	filters map[string]filterSpec
	tags    map[string]TagParseFunc
}

// NewLibrary returns an empty library.
func NewLibrary() *Library {
	return &Library{filters: map[string]filterSpec{}, tags: map[string]TagParseFunc{}}
}

// FilterFunc is a custom filter. value is the value in front of the filter
// and arg the argument after the colon, nil without one. A string marked
// with MarkSafe is returned as safe HTML; another string is escaped on
// output when autoescaping is on.
type FilterFunc func(value, arg any) (any, error)

// FilterOption changes how a filter of Library.Filter is called.
type FilterOption func(*filterSpec)

// filterSpec is a registered filter with its options.
type filterSpec struct {
	fn     FilterFunc
	str    bool
	isSafe bool
}

// StringFilter converts the value to its text before the filter gets it,
// Django's stringfilter decorator.
func StringFilter() FilterOption { return func(s *filterSpec) { s.str = true } }

// IsSafe marks the string that the filter returns as safe HTML when the
// value was safe HTML, Django's is_safe=True. Use it for a filter that adds
// no HTML special characters, such as one that cuts a string.
func IsSafe() FilterOption { return func(s *filterSpec) { s.isSafe = true } }

// Filter adds the filter name.
func (l *Library) Filter(name string, fn FilterFunc, opts ...FilterOption) {
	spec := filterSpec{fn: fn}
	for _, opt := range opts {
		opt(&spec)
	}
	l.filters[name] = spec
}

// TagParseFunc compiles a custom tag, Django's compilation function of
// Library.tag. It reads the arguments of the tag from p and returns the
// function that renders the tag. An error is a syntax error of the template.
type TagParseFunc func(p *TagParser) (TagFunc, error)

// TagFunc renders a custom tag. The output is written as it is, without
// escaping, as Django writes the output of Node.render.
type TagFunc func(c *TagContext) (string, error)

// Tag adds the tag name, compiled by parse.
func (l *Library) Tag(name string, parse TagParseFunc) { l.tags[name] = parse }

// TagParser reads the arguments of a custom tag, the tokens after the tag
// name, when the template compiles.
type TagParser struct {
	name  string
	start *pongo2.Token
	args  *pongo2.Parser
	doc   *pongo2.Parser
}

// TagName returns the name of the tag.
func (p *TagParser) TagName() string { return p.name }

// Remaining returns the number of tokens left. A string literal, a name, a
// number and a symbol such as "|" or ":" are one token each.
func (p *TagParser) Remaining() int { return p.args.Remaining() }

// Word consumes the next token and returns true when it is the bare word w,
// such as "as" or "for". Otherwise it consumes nothing.
func (p *TagParser) Word(w string) bool {
	if p.args.Match(pongo2.TokenIdentifier, w) != nil {
		return true
	}
	return p.args.Match(pongo2.TokenKeyword, w) != nil
}

// PeekWord reports whether the next token is the bare word w, without
// consuming it.
func (p *TagParser) PeekWord(w string) bool {
	return p.args.Peek(pongo2.TokenIdentifier, w) != nil || p.args.Peek(pongo2.TokenKeyword, w) != nil
}

// Name consumes the next token and returns it when it is a variable name,
// such as the name after "as". Otherwise it consumes nothing and returns
// false.
func (p *TagParser) Name() (string, bool) {
	tok := p.args.MatchType(pongo2.TokenIdentifier)
	if tok == nil {
		return "", false
	}
	return tok.Val, true
}

// Expr consumes a value: a literal or a variable, with filters, such as
// "'/about/'" or "page.url|lower". TagContext.Eval computes it when the
// tag renders.
func (p *TagParser) Expr() (*Expr, error) {
	if p.args.Remaining() == 0 {
		return nil, p.Errorf("'%s' expects a value", p.name)
	}
	e, err := p.args.ParseExpression()
	if err != nil {
		return nil, err
	}
	return &Expr{e: e}, nil
}

// Digits consumes the next token and returns it when it is a number written
// with digits only, such as the limit of {% get_admin_log 10 as log %}
// (Python's str.isdigit on a word of the tag). Otherwise it consumes nothing.
func (p *TagParser) Digits() (string, bool) {
	tok := p.args.PeekType(pongo2.TokenNumber)
	if tok == nil || tok.Val == "" || strings.Trim(tok.Val, "0123456789") != "" {
		return "", false
	}
	p.args.Consume()
	return tok.Val, true
}

// Errorf returns a syntax error of the tag.
func (p *TagParser) Errorf(format string, args ...any) error {
	return p.args.Error(fmt.Sprintf(format, args...), p.start)
}

// ParseBlock compiles the body of a block tag up to the first of the end
// tags, Django's parser.parse(end). It returns the body and a TagParser for
// the arguments of the end tag, whose TagName is the end tag found.
func (p *TagParser) ParseBlock(end ...string) (*Block, *TagParser, error) {
	body, endArgs, err := p.doc.WrapUntilTag(end...)
	if err != nil {
		return nil, nil, blockError(p, err, end)
	}
	tok := p.start
	if endArgs.Remaining() > 0 {
		tok = endArgs.Current()
	}
	return &Block{body: body}, &TagParser{name: body.Endtag, start: tok, args: endArgs, doc: p.doc}, nil
}

// blockError rewrites the pongo2 error of a block without its end tag or
// with an unknown tag to the message of Django's
// Parser.unclosed_block_tag or invalid_block_tag.
func blockError(p *TagParser, err *pongo2.Error, end []string) *pongo2.Error {
	if err.OrigError == nil {
		return err
	}
	msg := err.OrigError.Error()
	if msg == fmt.Sprintf("Unexpected EOF, expected tag %s.", strings.Join(end, " or ")) {
		return p.args.Error(fmt.Sprintf("Unclosed tag on line %d: '%s'. Looking for one of: %s.",
			p.start.Line, p.name, strings.Join(end, ", ")), p.start)
	}
	if tok := err.Token; tok != nil && msg == fmt.Sprintf("Tag '%s' not found (or beginning tag not provided)", tok.Val) {
		return p.args.Error(fmt.Sprintf("Invalid block tag on line %d: '%s', expected %s. "+
			"Did you forget to register or load this tag?", tok.Line, tok.Val, textList(end)), tok)
	}
	return err
}

// Block is the compiled body of a block tag, see TagParser.ParseBlock.
type Block struct {
	body *pongo2.NodeWrapper
}

// Expr is a value in the arguments of a custom tag, see TagParser.Expr.
type Expr struct {
	e pongo2.IEvaluator
}

// TagContext is the template context that a custom tag renders in.
type TagContext struct {
	ctx *pongo2.ExecutionContext
}

// Eval computes e. A variable that is not in the context is nil.
func (c *TagContext) Eval(e *Expr) (any, error) {
	v, err := e.e.Evaluate(c.ctx)
	if err != nil {
		return nil, err
	}
	return v.Interface(), nil
}

// Get returns the variable name of the context.
func (c *TagContext) Get(name string) (any, bool) {
	if v, ok := c.ctx.Private[name]; ok {
		return v, true
	}
	v, ok := c.ctx.Public[name]
	return v, ok
}

// Set sets the variable name for the rest of the block that the tag is in,
// as Django's context[name] = value in Node.render. The value is converted
// as the values of the context of a render are: a model instance or a
// ModelMap prints its label HTML-escaped, and a time prints in the current
// time zone of the render.
func (c *TagContext) Set(name string, value any) {
	conv := converter{}
	if st := stateFrom(c.ctx); st != nil {
		conv.zone = &st.zone
		if st.engine != nil {
			conv.lookup = st.engine.modelLookup()
		}
	}
	c.ctx.Private[name] = conv.value(value, 0)
}

// Render renders the body b of the tag and returns the output, HTML ready
// to write, as Django's NodeList.render.
func (c *TagContext) Render(b *Block) (string, error) {
	var out strings.Builder
	if err := b.body.Execute(c.ctx, &out); err != nil {
		return "", err
	}
	return out.String(), nil
}

// Autoescape reports whether autoescaping is on where the tag is.
func (c *TagContext) Autoescape() bool { return c.ctx.Autoescape }

// Request returns the request of a render with a request, nil otherwise.
func (c *TagContext) Request() *http.Request {
	if st := stateFrom(c.ctx); st != nil {
		return st.request
	}
	return nil
}

// Context returns the context of the request, or context.Background
// without a request.
func (c *TagContext) Context() context.Context {
	if r := c.Request(); r != nil {
		return r.Context()
	}
	return context.Background()
}

// The registered filters and tags, by name. pongo2 has one process-global
// registry without removal, so each name is registered there once with a
// function that looks up the current entry here.
var (
	libMu      sync.Mutex
	libFilters = map[string]filterSpec{}
	libTags    = map[string]TagParseFunc{}
	// stubFilters and stubTags hold the names registered with pongo2.
	stubFilters = map[string]bool{}
	stubTags    = map[string]bool{}
)

// Register makes the filters and tags of lib available in every template
// and returns a function that removes them again, putting back what an
// earlier Register call set for the same names. Call it at program start,
// before the first template compiles, as pongo2's registry is not safe for
// concurrent use; a test that registers a library must not run in parallel
// with tests that render templates. Register panics on the name of a
// built-in filter or tag.
func Register(lib *Library) (restore func()) {
	libMu.Lock()
	defer libMu.Unlock()
	prevFilters := map[string]*filterSpec{}
	for name, spec := range lib.filters {
		if !stubFilters[name] {
			if pongo2.FilterExists(name) {
				panic(fmt.Sprintf("templates: register filter %q: it is a built-in filter", name))
			}
			if err := pongo2.RegisterFilter(name, libraryFilter(name)); err != nil {
				panic(fmt.Sprintf("templates: register filter %q: %v", name, err))
			}
			stubFilters[name] = true
		}
		if prev, ok := libFilters[name]; ok {
			prevFilters[name] = &prev
		} else {
			prevFilters[name] = nil
		}
		libFilters[name] = spec
	}
	prevTags := map[string]TagParseFunc{}
	for name, parse := range lib.tags {
		if !stubTags[name] {
			if err := pongo2.RegisterTag(name, libraryTag(name)); err != nil {
				panic(fmt.Sprintf("templates: register tag %q: it is a built-in tag", name))
			}
			stubTags[name] = true
		}
		prevTags[name] = libTags[name]
		libTags[name] = parse
	}
	return func() {
		libMu.Lock()
		defer libMu.Unlock()
		for name, prev := range prevFilters {
			if prev == nil {
				delete(libFilters, name)
			} else {
				libFilters[name] = *prev
			}
		}
		for name, prev := range prevTags {
			if prev == nil {
				delete(libTags, name)
			} else {
				libTags[name] = prev
			}
		}
	}
}

// libraryFilter returns the pongo2 filter that calls the registered filter
// name.
func libraryFilter(name string) pongo2.FilterFunction {
	return func(in, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
		libMu.Lock()
		spec, ok := libFilters[name]
		libMu.Unlock()
		if !ok {
			return nil, &pongo2.Error{Sender: "filter:" + name, OrigError: fmt.Errorf("templates: the filter %q is not registered", name)}
		}
		in, _ = filterOut(in, nil)
		safe := isSafe(in)
		var value any
		if spec.str {
			value = text(in)
		} else {
			value = in.Interface()
		}
		var arg any
		if param != nil && !param.IsNil() {
			arg = param.Interface()
		}
		out, err := spec.fn(value, arg)
		if err != nil {
			return nil, &pongo2.Error{Sender: "filter:" + name, OrigError: err}
		}
		if v, ok := out.(*pongo2.Value); ok {
			return v, nil
		}
		if s, ok := out.(string); ok && spec.isSafe && safe {
			return pongo2.AsSafeValue(s), nil
		}
		return pongo2.AsValue(out), nil
	}
}

// libraryTag returns the pongo2 tag that compiles the registered tag name.
func libraryTag(name string) pongo2.TagParser {
	return func(doc *pongo2.Parser, start *pongo2.Token, args *pongo2.Parser) (pongo2.INodeTag, *pongo2.Error) {
		libMu.Lock()
		parse, ok := libTags[name]
		libMu.Unlock()
		if !ok {
			return nil, args.Error(fmt.Sprintf("Invalid block tag on line %d: '%s'. Did you forget to register or load this tag?", start.Line, name), start)
		}
		fn, err := parse(&TagParser{name: name, start: start, args: args, doc: doc})
		if err != nil {
			var perr *pongo2.Error
			if errors.As(err, &perr) {
				return nil, perr
			}
			return nil, args.Error(err.Error(), start)
		}
		return &libraryTagNode{start: start, fn: fn}, nil
	}
}

// libraryTagNode is a compiled custom tag.
type libraryTagNode struct {
	start *pongo2.Token
	fn    TagFunc
}

// Execute writes the output of the tag.
func (n *libraryTagNode) Execute(ctx *pongo2.ExecutionContext, w pongo2.TemplateWriter) *pongo2.Error {
	out, err := n.fn(&TagContext{ctx: ctx})
	if err != nil {
		var perr *pongo2.Error
		if errors.As(err, &perr) {
			return perr
		}
		return ctx.OrigError(err, n.start)
	}
	if _, err := w.WriteString(out); err != nil {
		return ctx.OrigError(err, n.start)
	}
	return nil
}
