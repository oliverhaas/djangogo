package views

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"runtime"
	"slices"

	"github.com/oliverhaas/djangogo/templates"
)

// ErrContentNotRendered is the error of TemplateResponse.Content before the
// response is rendered, Django's ContentNotRenderedError.
var ErrContentNotRendered = errors.New("The response content must be rendered before it can be accessed.") //nolint:revive,staticcheck // Django's message

// TemplateResponse is a response that renders its template when it is
// written, Django's TemplateResponse, or SimpleTemplateResponse without a
// Request. Until then the hooks of ProcessTemplateResponse can change its
// templates and context. The generic views write one.
type TemplateResponse struct {
	// Templates names the template, or the candidates of which the first
	// that exists renders (template_name).
	Templates []string
	// Context is the context of the template (context_data).
	Context map[string]any
	// Status is the HTTP status (status_code).
	Status int
	// Header holds the headers of the response, with the Content-Type.
	Header http.Header
	// Engine renders the template.
	Engine *templates.Engine
	// Request is the request whose context processors the template sees.
	// Without it the template renders with Context alone, as with Django's
	// SimpleTemplateResponse.
	Request *http.Request

	content   []byte
	rendered  bool
	callbacks []func(*TemplateResponse) *TemplateResponse
}

// NewTemplateResponse returns an unrendered response of the template name
// with ctx for r, Django's TemplateResponse(request, template, context).
// WithStatus and WithContentType set the status, 200 by default, and the
// Content-Type, "text/html; charset=utf-8" by default. Set Templates for a
// list of candidates.
func NewTemplateResponse(
	r *http.Request, e *templates.Engine, name string, ctx map[string]any, opts ...ResponseOption,
) *TemplateResponse {
	return newTemplateResponse(r, e, []string{name}, ctx, opts)
}

// NewSimpleTemplateResponse is NewTemplateResponse without a request,
// Django's SimpleTemplateResponse: no context processor runs.
func NewSimpleTemplateResponse(e *templates.Engine, name string, ctx map[string]any, opts ...ResponseOption) *TemplateResponse {
	return newTemplateResponse(nil, e, []string{name}, ctx, opts)
}

// newTemplateResponse returns an unrendered response of the first template
// of names that exists.
func newTemplateResponse(
	r *http.Request, e *templates.Engine, names []string, ctx map[string]any, opts []ResponseOption,
) *TemplateResponse {
	cfg := newResponseConfig("text/html; charset=utf-8", opts)
	h := http.Header{}
	h.Set("Content-Type", cfg.contentType)
	return &TemplateResponse{Templates: names, Context: ctx, Status: cfg.status, Header: h, Engine: e, Request: r}
}

// IsRendered reports whether the response has its content (is_rendered).
func (t *TemplateResponse) IsRendered() bool { return t.rendered }

// RenderedContent renders the template with the context and returns the
// output, without keeping it as the content (rendered_content).
func (t *TemplateResponse) RenderedContent() (string, error) {
	return renderCandidates(t.Request, t.Engine, t.Templates, t.Context)
}

// Render renders the content once, then runs the post-render callbacks, as
// Django's render does. A response that has its content keeps it. Render
// returns the response, or the last response a callback returned.
func (t *TemplateResponse) Render() (*TemplateResponse, error) {
	if t.rendered {
		return t, nil
	}
	out, err := t.RenderedContent()
	if err != nil {
		return nil, err
	}
	t.SetContent([]byte(out))
	resp := t
	for _, callback := range t.callbacks {
		if next := callback(resp); next != nil {
			resp = next
		}
	}
	return resp, nil
}

// AddPostRenderCallback adds callback to the callbacks that Render runs with
// the rendered response (add_post_render_callback). A callback may return
// another response, or nil to keep the response. On a rendered response the
// callback runs at once.
func (t *TemplateResponse) AddPostRenderCallback(callback func(*TemplateResponse) *TemplateResponse) {
	if t.rendered {
		callback(t)
		return
	}
	t.callbacks = append(t.callbacks, callback)
}

// Content returns the rendered content, or ErrContentNotRendered before
// Render.
func (t *TemplateResponse) Content() ([]byte, error) {
	if !t.rendered {
		return nil, ErrContentNotRendered
	}
	return t.content, nil
}

// SetContent sets the content of the response, which counts as rendered
// from then on.
func (t *TemplateResponse) SetContent(content []byte) {
	t.content = content
	t.rendered = true
}

// ServeHTTP writes the response with Respond.
func (t *TemplateResponse) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = t.Respond(w, r)
}

// Respond writes the response to w, as Django's handler does with the
// TemplateResponse of a view: the hooks of ProcessTemplateResponse run
// first, then the response renders. On failure Respond answers with the 500
// page (see ServeError) and returns the error; a view of type HandlerFunc
// may return that error as it is.
func (t *TemplateResponse) Respond(w http.ResponseWriter, r *http.Request) error {
	err := t.write(w, r)
	var written *writtenError
	if err == nil || errors.As(err, &written) {
		return err
	}
	ServeError(w, r, t.Engine, err)
	return &writtenError{err: err}
}

// write runs the hooks of r, renders the response and writes it. It writes
// nothing when it returns an error before the status line.
func (t *TemplateResponse) write(w http.ResponseWriter, r *http.Request) error {
	resp := t
	for _, hook := range slices.Backward(templateResponseHooks(r.Context())) {
		next := hook(r, resp)
		if next == nil {
			return fmt.Errorf("%s didn't return a TemplateResponse. It returned nil instead.", hookName(hook)) //nolint:revive,staticcheck // Django's message
		}
		resp = next
	}
	resp, err := resp.Render()
	if err != nil {
		return err
	}
	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	w.WriteHeader(resp.Status)
	if _, err := w.Write(resp.content); err != nil {
		// The status line is out already, so no error page can follow.
		return &writtenError{err: err}
	}
	return nil
}

// respondTemplate writes the template response of a generic view: the
// first template of names that exists, with ctx. It writes nothing when it
// returns an error, so the caller can still answer with an error page.
func respondTemplate(
	w http.ResponseWriter, r *http.Request, e *templates.Engine,
	names []string, ctx map[string]any, opts ...ResponseOption,
) error {
	return newTemplateResponse(r, e, names, ctx, opts).write(w, r)
}

// TemplateResponseHook is the process_template_response method of a Django
// middleware. It gets the unrendered response of a view and returns it, or
// another response, to render. A nil response is an error.
type TemplateResponseHook func(r *http.Request, resp *TemplateResponse) *TemplateResponse

// templateResponseKey is the context key of the template response hooks of
// a request.
type templateResponseKey struct{}

// templateResponseHooks returns the template response hooks of ctx, the
// outermost first.
func templateResponseHooks(ctx context.Context) []TemplateResponseHook {
	hooks, _ := ctx.Value(templateResponseKey{}).([]TemplateResponseHook)
	return hooks
}

// ProcessTemplateResponse returns a middleware that adds hook to the
// template response hooks of the request, Django's process_template_response.
// When a TemplateResponse is written, the hooks run from the innermost
// middleware out, before it renders.
func ProcessTemplateResponse(hook TemplateResponseHook) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hooks := append(slices.Clip(templateResponseHooks(r.Context())), hook)
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), templateResponseKey{}, hooks)))
		})
	}
}

// hookName names hook in the error of a nil response: its function name.
func hookName(hook TemplateResponseHook) string {
	if f := runtime.FuncForPC(reflect.ValueOf(hook).Pointer()); f != nil {
		return f.Name()
	}
	return "The template response hook"
}
