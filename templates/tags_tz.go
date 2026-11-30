package templates

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/flosch/pongo2/v6"

	"github.com/oliverhaas/djangogo/timezone"
)

// zoneState is the time zone a render shows times in, what Django keeps in
// the current time zone and in context.use_tz. {% timezone %} and
// {% localtime %} change it for their body.
type zoneState struct {
	// loc is the current time zone, Django's get_current_timezone.
	loc *time.Location
	// convert is Django's context.use_tz: a time prints in loc. Without it a
	// time prints in its own location.
	convert bool
}

// zoneOf returns the time zone state a render starts with: the current
// time zone of the request, or the default one, and USE_TZ.
func zoneOf(st *renderState) zoneState {
	loc := timezone.Default()
	if st.request != nil {
		loc = timezone.Current(st.request.Context())
	}
	return zoneState{loc: loc, convert: timezone.CurrentConfig().UseTZ}
}

// localTime returns t as the date and time filters and {{ t }} show it,
// Django's template_localtime: in the current time zone of the render, or
// in its own location under {% localtime off %}. A time outside a render
// is shown in the default time zone with USE_TZ.
func localTime(t time.Time, zone *zoneState) time.Time {
	if zone != nil {
		if !zone.convert {
			return t
		}
		return t.In(zone.loc)
	}
	if timezone.CurrentConfig().UseTZ {
		return t.In(timezone.Default())
	}
	return t
}

// asDateTime returns the time.Time in v and the zone state of the render it
// belongs to, ok false for any other value.
func asDateTime(v *pongo2.Value) (t time.Time, zone *zoneState, ok bool) {
	switch x := v.Interface().(type) {
	case templateTime:
		return x.Time, x.zone, true
	case time.Time:
		return x, nil, true
	case *time.Time:
		if x != nil {
			return *x, nil, true
		}
	}
	return time.Time{}, nil, false
}

// shiftTime returns t in loc, printed in loc whatever the current time zone
// is, Django's do_timezone.
func shiftTime(t time.Time, zone *zoneState, loc *time.Location) *pongo2.Value {
	return pongo2.AsValue(templateTime{Time: t.In(loc), zone: zone, fixed: true})
}

// filterLocaltime implements the localtime filter of Django's tz library:
// the time in the current time zone. A value that is no time gives "".
func filterLocaltime(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	t, zone, ok := asDateTime(in)
	if !ok {
		return pongo2.AsValue(""), nil
	}
	loc := timezone.Default()
	if zone != nil {
		loc = zone.loc
	}
	return shiftTime(t, zone, loc), nil
}

// filterUTC implements the utc filter of Django's tz library: the time in
// UTC. A value that is no time gives "".
func filterUTC(in, _ *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	t, zone, ok := asDateTime(in)
	if !ok {
		return pongo2.AsValue(""), nil
	}
	return shiftTime(t, zone, time.UTC), nil
}

// filterTimezone implements the timezone filter of Django's tz library: the
// time in the time zone of the argument, a *time.Location or the name of a
// zone of the IANA database. A value that is no time and an argument that
// is no time zone give "".
func filterTimezone(in, param *pongo2.Value) (*pongo2.Value, *pongo2.Error) {
	t, zone, ok := asDateTime(in)
	if !ok {
		return pongo2.AsValue(""), nil
	}
	// Django gives "" for a name that is no zone, so the error is dropped.
	if loc, err := asLocation(param.Interface()); err == nil && loc != nil {
		return shiftTime(t, zone, loc), nil
	}
	return pongo2.AsValue(""), nil
}

// errInvalidTimezone is the error of a value that names no time zone.
var errInvalidTimezone = errors.New("invalid timezone")

// asLocation returns the time zone of v: a *time.Location, or the zone of
// the IANA database a string names. It is nil for nil.
func asLocation(v any) (*time.Location, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case *time.Location:
		return x, nil
	case string:
		loc, err := time.LoadLocation(x)
		if err != nil || x == "" {
			return nil, fmt.Errorf("%w: %q", errInvalidTimezone, x)
		}
		return loc, nil
	}
	return nil, fmt.Errorf("%w: %v", errInvalidTimezone, v)
}

// localtimeTagNode implements {% localtime on|off %} of Django's tz library.
type localtimeTagNode struct {
	body    *pongo2.NodeWrapper
	convert bool
}

// Execute renders the body with times converted to the current time zone,
// or shown in their own location for off.
func (n *localtimeTagNode) Execute(ctx *pongo2.ExecutionContext, w pongo2.TemplateWriter) *pongo2.Error {
	st := stateFrom(ctx)
	if st == nil {
		return n.body.Execute(ctx, w)
	}
	prev := st.zone.convert
	st.zone.convert = n.convert
	defer func() { st.zone.convert = prev }()
	return n.body.Execute(ctx, w)
}

// localtimeTagParser parses {% localtime [on|off] %} up to
// {% endlocaltime %}.
func localtimeTagParser(doc *pongo2.Parser, _ *pongo2.Token, args *pongo2.Parser) (pongo2.INodeTag, *pongo2.Error) {
	node := &localtimeTagNode{convert: true}
	if args.Remaining() > 0 {
		tok := args.Current()
		if args.Remaining() > 1 || tok.Val != "on" && tok.Val != "off" {
			return nil, args.Error("'localtime' argument should be 'on' or 'off'", nil)
		}
		node.convert = tok.Val == "on"
		args.Consume()
	}
	body, endArgs, err := doc.WrapUntilTag("endlocaltime")
	if err != nil {
		return nil, err
	}
	if endArgs.Count() > 0 {
		return nil, endArgs.Error("Arguments not allowed here.", nil)
	}
	node.body = body
	return node, nil
}

// timezoneTagNode implements {% timezone tz %} of Django's tz library.
type timezoneTagNode struct {
	body *pongo2.NodeWrapper
	tz   pongo2.IEvaluator
}

// Execute renders the body with the time zone of the argument as the
// current one, the default time zone for None.
func (n *timezoneTagNode) Execute(ctx *pongo2.ExecutionContext, w pongo2.TemplateWriter) *pongo2.Error {
	val, perr := n.tz.Evaluate(ctx)
	if perr != nil {
		return perr
	}
	loc, err := asLocation(val.Interface())
	if err != nil {
		return ctx.OrigError(err, nil)
	}
	if loc == nil {
		loc = timezone.Default()
	}
	st := stateFrom(ctx)
	if st == nil {
		return n.body.Execute(ctx, w)
	}
	prev := st.zone.loc
	st.zone.loc = loc
	defer func() { st.zone.loc = prev }()
	return n.body.Execute(ctx, w)
}

// timezoneTagParser parses {% timezone tz %} up to {% endtimezone %}.
func timezoneTagParser(doc *pongo2.Parser, _ *pongo2.Token, args *pongo2.Parser) (pongo2.INodeTag, *pongo2.Error) {
	tz, err := args.ParseExpression()
	if err != nil {
		return nil, err
	}
	if args.Remaining() > 0 {
		return nil, args.Error("'timezone' takes one argument (timezone)", nil)
	}
	body, endArgs, err := doc.WrapUntilTag("endtimezone")
	if err != nil {
		return nil, err
	}
	if endArgs.Count() > 0 {
		return nil, endArgs.Error("Arguments not allowed here.", nil)
	}
	return &timezoneTagNode{body: body, tz: tz}, nil
}

// getCurrentTimezoneTagNode implements {% get_current_timezone as name %}
// of Django's tz library.
type getCurrentTimezoneTagNode struct {
	name string
}

// Execute stores the name of the current time zone.
func (n *getCurrentTimezoneTagNode) Execute(ctx *pongo2.ExecutionContext, _ pongo2.TemplateWriter) *pongo2.Error {
	name := timezone.DefaultName()
	if st := stateFrom(ctx); st != nil {
		name = timezone.Name(st.zone.loc)
	}
	ctx.Private[n.name] = name
	return nil
}

// getCurrentTimezoneTagParser parses {% get_current_timezone as name %}.
func getCurrentTimezoneTagParser(_ *pongo2.Parser, start *pongo2.Token, args *pongo2.Parser) (pongo2.INodeTag, *pongo2.Error) {
	bits := make([]string, 1, 1+args.Count())
	bits[0] = "'get_current_timezone'"
	for i := range args.Count() {
		bits = append(bits, "'"+args.Get(i).Val+"'")
	}
	if args.Count() != 2 || args.Get(0).Val != "as" || args.Get(1).Typ != pongo2.TokenIdentifier {
		return nil, args.Error(fmt.Sprintf("'get_current_timezone' requires 'as variable' (got [%s])", strings.Join(bits, ", ")), start)
	}
	return &getCurrentTimezoneTagNode{name: args.Get(1).Val}, nil
}
