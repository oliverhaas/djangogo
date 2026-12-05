package templates

import "github.com/flosch/pongo2/v6"

// Template is a compiled template, Django's Template: what Engine.GetTemplate
// and Engine.FromString return. Render renders it. A view can also put it in
// the context of a render: {% include %} and {% extends %} take a Template
// in place of a template name, as in Django, and an inclusion tag of
// Library.InclusionTagTemplate renders one.
type Template struct {
	engine *Engine
	// name is the template name, "" for a template given as a string.
	name string
	// source is the source of a template given as a string.
	source []byte
	tpl    *pongo2.Template
}

// GetTemplate compiles the template name, Django's Engine.get_template. The
// error is a *TemplateDoesNotExist when no source has it.
func (e *Engine) GetTemplate(name string) (*Template, error) {
	tpl, err := e.load(name)
	if err != nil {
		return nil, err
	}
	return &Template{engine: e, name: name, tpl: tpl}, nil
}

// FromString compiles a template given as a source string, Django's
// Engine.from_string.
func (e *Engine) FromString(src string) (*Template, error) {
	tpl, err := e.parseString([]byte(src), "", served{})
	if err != nil {
		return nil, err
	}
	return &Template{engine: e, source: []byte(src), tpl: tpl}, nil
}

// Name returns the name of the template, "" for a template given as a
// string.
func (t *Template) Name() string { return t.name }

// Render renders the template with ctx, as Engine.Render and
// Engine.RenderString do.
func (t *Template) Render(ctx map[string]any) (string, error) {
	if t.name == "" {
		return t.engine.executeString(t.tpl, t.source, ctx, nil)
	}
	return t.engine.renderTemplate(t.name, t.tpl, ctx)
}
