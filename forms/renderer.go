package forms

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/oliverhaas/djangogo/templates"
)

// Renderer renders a named template with a context, Django's form renderer
// (django.forms.renderers). Forms, bound fields, error lists, labels and
// formsets render through it, each under the name of its template, Django's
// template_name, and with its context, Django's get_context(). A
// TemplateRenderer renders Django's built-in templates and gives the others to
// its Engine, such as a *templates.Engine.
type Renderer interface {
	Render(name string, ctx map[string]any) (string, error)
}

// RendererFunc adapts a function to a Renderer.
type RendererFunc func(name string, ctx map[string]any) (string, error)

// Render calls fn.
func (fn RendererFunc) Render(name string, ctx map[string]any) (string, error) { return fn(name, ctx) }

// The names of Django's built-in form templates. A TemplateRenderer renders
// them in Go code; another Renderer gets them as the names to render.
const (
	// FormTemplateDiv, FormTemplateP, FormTemplateTable and FormTemplateUL
	// are the layouts of AsDiv, AsP, AsTable and AsUL of a form.
	FormTemplateDiv   = "django/forms/div.html"
	FormTemplateP     = "django/forms/p.html"
	FormTemplateTable = "django/forms/table.html"
	FormTemplateUL    = "django/forms/ul.html"
	// FieldTemplate is the layout of AsFieldGroup of a bound field.
	FieldTemplate = "django/forms/field.html"
	// LabelTemplate is the <label> or <legend> tag of a bound field.
	LabelTemplate = "django/forms/label.html"
	// FormSetTemplateDiv, FormSetTemplateP, FormSetTemplateTable and
	// FormSetTemplateUL are the layouts of AsDiv, AsP, AsTable and AsUL of a
	// formset.
	FormSetTemplateDiv   = "django/forms/formsets/div.html"
	FormSetTemplateP     = "django/forms/formsets/p.html"
	FormSetTemplateTable = "django/forms/formsets/table.html"
	FormSetTemplateUL    = "django/forms/formsets/ul.html"
	// ErrorListTemplate is the layout of String of an ErrorList, and
	// ErrorDictTemplate that of an ErrorDict.
	ErrorListTemplate = "django/forms/errors/list/default.html"
	ErrorDictTemplate = "django/forms/errors/dict/default.html"
)

// TemplateRenderer is the default Renderer, Django's DjangoTemplates and
// TemplatesSetting renderers. It renders Django's built-in form templates in
// Go code and every other template with Engine. Its template names apply to
// the forms, fields and formsets that name no template of their own. A
// Renderer of its own embeds a TemplateRenderer to keep these names and calls
// its Render for the templates it does not render itself, as a subclass of
// DjangoTemplates calls super().render().
type TemplateRenderer struct {
	// Engine renders the templates that are not Django's built-in ones, such
	// as the *templates.Engine of the application. Without it only the
	// built-in templates render.
	Engine Renderer
	// FormTemplateName names the template of String of a form, Django's
	// form_template_name; empty means FormTemplateDiv.
	FormTemplateName string
	// FieldTemplateName names the template of AsFieldGroup of a bound field,
	// Django's field_template_name; empty means FieldTemplate.
	FieldTemplateName string
	// FormSetTemplateName names the template of String of a formset,
	// Django's formset_template_name; empty means FormSetTemplateDiv.
	FormSetTemplateName string
}

// Render renders one of Django's built-in templates from the form, formset,
// field, errors or label in ctx, and any other template with Engine. As
// Django's renderer, it strips the white space around the output of Engine.
func (r TemplateRenderer) Render(name string, ctx map[string]any) (string, error) {
	if out, ok := renderBuiltIn(name, ctx); ok {
		return out, nil
	}
	if r.Engine == nil {
		return "", &templates.TemplateDoesNotExist{Name: name}
	}
	out, err := r.Engine.Render(name, ctx)
	return strings.TrimSpace(out), err
}

// templateNames returns the renderer itself, whose template names apply.
func (r TemplateRenderer) templateNames() TemplateRenderer { return r }

// templateNamer is a TemplateRenderer or a Renderer that embeds one.
type templateNamer interface{ templateNames() TemplateRenderer }

// rendererNames returns the template names of r with Django's defaults in
// place of the empty ones. A Renderer without a TemplateRenderer has the
// defaults, as Django's BaseRenderer.
func rendererNames(r Renderer) TemplateRenderer {
	var names TemplateRenderer
	if n, ok := r.(templateNamer); ok {
		names = n.templateNames()
	}
	if names.FormTemplateName == "" {
		names.FormTemplateName = FormTemplateDiv
	}
	if names.FieldTemplateName == "" {
		names.FieldTemplateName = FieldTemplate
	}
	if names.FormSetTemplateName == "" {
		names.FormSetTemplateName = FormSetTemplateDiv
	}
	return names
}

// Config holds the settings of Django that the forms read.
type Config struct {
	// Renderer renders the forms, formsets and error lists that have no
	// renderer of their own, Django's FORM_RENDERER. Nil means a
	// TemplateRenderer without an Engine. The application sets a
	// TemplateRenderer over its template engine.
	Renderer Renderer
}

// current is the active configuration. It is replaced as a whole, so a
// reader never sees a half-applied change.
var current atomic.Pointer[Config]

// Configure replaces the settings and returns a function that puts the
// previous ones back. A test that changes the settings defers the restore
// function and must not run in parallel with other tests.
func Configure(cfg Config) (restore func()) {
	next := cfg
	prev := current.Swap(&next)
	return func() { current.Store(prev) }
}

// DefaultRenderer returns the configured Renderer, Django's
// get_default_renderer(): Config.Renderer, or a TemplateRenderer without an
// Engine.
func DefaultRenderer() Renderer {
	if cfg := current.Load(); cfg != nil && cfg.Renderer != nil {
		return cfg.Renderer
	}
	return TemplateRenderer{}
}

// builtInRenderer is a value with layouts of Django's built-in templates.
type builtInRenderer interface {
	// builtIn renders the built-in template name, or reports false for a
	// name that is not one of its templates.
	builtIn(name string) (string, bool)
}

// renderBuiltIn renders one of Django's built-in templates from the value of
// ctx it is about, or reports false.
func renderBuiltIn(name string, ctx map[string]any) (string, bool) {
	for _, key := range [...]string{"form", "formset", "field", "errors", "label"} {
		v := ctx[key]
		if key == "form" {
			if f, ok := FormOf(v); ok {
				v = f
			}
		}
		if b, ok := v.(builtInRenderer); ok {
			if out, ok := b.builtIn(name); ok {
				return out, true
			}
		}
	}
	return "", false
}

// render renders the template name of self with r and the context ctx
// returns. A TemplateRenderer renders the built-in templates of self in Go
// code without building the context.
func render(r Renderer, name string, self builtInRenderer, ctx func() map[string]any) (string, error) {
	switch r.(type) {
	case TemplateRenderer, *TemplateRenderer:
		if out, ok := self.builtIn(name); ok {
			return out, nil
		}
	}
	out, err := r.Render(name, ctx())
	if err != nil {
		return "", fmt.Errorf("forms: render %q: %w", name, err)
	}
	return out, nil
}

// renderOwner is the form or formset an error list belongs to: its renderer
// renders the list, and a failure to render it is the owner's.
type renderOwner interface {
	renderer() Renderer
	fail(err error)
}

// labelParts is the label of a bound field in the context of its template.
// Printed, it is the escaped label text with its suffix, Django's "label" of
// the context.
type labelParts struct {
	contents string
	tag      string
	attrs    Attrs
	useTag   bool
}

// String returns the escaped label text.
func (p labelParts) String() string { return p.contents }

// HTML returns the escaped label text; templates print it without escaping.
func (p labelParts) HTML() string { return p.contents }

// builtIn renders LabelTemplate: the tag around the text, or the bare text
// without an id.
func (p labelParts) builtIn(name string) (string, bool) {
	if name != LabelTemplate {
		return "", false
	}
	if !p.useTag {
		return p.contents, true
	}
	return "<" + p.tag + RenderAttrs(p.attrs) + ">" + p.contents + "</" + p.tag + ">", true
}
