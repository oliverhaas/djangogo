package views

import (
	_ "embed" // the technical 404 page
	"errors"
	"net/http"
	"strings"

	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// technical404Template is Django's django/views/templates/technical_404.html.
//
// Go: the page names Djan-Go-Go and its Debug setting where Django names
// Django, the module of the URLconf and DEBUG.
//
//go:embed templates/technical_404.html
var technical404Template string

// TechnicalNotFoundPage writes the technical 404 response, Django's
// technical_404_response: the page that ServeError writes for a 404 while
// Config.Debug is set, in place of the 404.html of the project. It shows the
// method and the URL of the request, the view that returned notFound ("Raised
// by", see urls.ResolverMatch.FuncPath) and the URL patterns that were tried.
//
// For a *urls.Resolver404 the page shows the path and the patterns of the
// error, which matched nothing. For any other error it shows the path of the
// request, the patterns up to the route of the view (ResolverMatch.Tried,
// which a urls.Router with Debug records) and the message of notFound. The
// bare ErrNotFound has no message, as Django's Http404().
func TechnicalNotFoundPage(w http.ResponseWriter, r *http.Request, notFound error) error {
	page, err := templates.New().RenderString(technical404Template, technical404Context(r, notFound))
	if err != nil {
		return err
	}
	writeHTML(w, http.StatusNotFound, page)
	return nil
}

// TechnicalNotFoundHandler returns a handler that answers every request with
// the technical 404 page for the path of the request in rt: the
// NotFoundHandler of a urls.Router while Debug is set, which lists the
// patterns the router tried.
//
//	router.NotFoundHandler = views.TechnicalNotFoundHandler(router)
func TechnicalNotFoundHandler(rt *urls.Router) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := rt.Resolve(r.URL.Path)
		if err == nil {
			// The path resolves while the router found no route for the
			// request: show the path without patterns.
			err = &urls.Resolver404{Path: r.URL.Path}
		}
		if pageErr := TechnicalNotFoundPage(w, r, err); pageErr != nil {
			logServerError(r, pageErr)
			writeHTML(w, http.StatusInternalServerError, defaultErrorPage("Server Error (500)", ""))
		}
	})
}

// technical404Context returns the context of the technical 404 page.
func technical404Context(r *http.Request, notFound error) map[string]any {
	requestPath := r.URL.Path
	resolved := true
	var tried [][]urls.TriedPattern
	match := urls.Match(r)
	var r404 *urls.Resolver404
	if errors.As(notFound, &r404) {
		requestPath = r404.Path
		tried = r404.Tried
		resolved = false
	} else if match != nil {
		tried = match.Tried
	}
	raisingViewName := ""
	if match != nil {
		raisingViewName = match.FuncPath()
	}
	return map[string]any{
		"request": map[string]any{
			"path_info":          r.URL.Path,
			"META":               map[string]any{"REQUEST_METHOD": r.Method},
			"build_absolute_uri": middleware.BuildAbsoluteURI(r, "", CurrentConfig().isSecure(r)),
		},
		"request_path":      strings.TrimPrefix(requestPath, "/"),
		"urlpatterns":       triedPatterns(tried),
		"resolved":          resolved,
		"reason":            technical404Reason(notFound),
		"raising_view_name": raisingViewName,
	}
}

// triedPatterns returns the tried patterns as the page reads them, Django's
// list of lists of URLPattern and URLResolver: one list per chain of
// includes, with the pattern and the name of each step.
func triedPatterns(tried [][]urls.TriedPattern) []any {
	out := make([]any, 0, len(tried))
	for _, chain := range tried {
		steps := make([]any, 0, len(chain))
		for _, t := range chain {
			steps = append(steps, map[string]any{"pattern": t.Pattern, "name": t.Name})
		}
		out = append(out, steps)
	}
	return out
}

// technical404Reason returns the message the page shows for notFound,
// Django's str(exception): the message of NotFound, nothing for the bare
// ErrNotFound and the text of any other error.
func technical404Reason(notFound error) string {
	var me *messageError
	switch {
	case errors.As(notFound, &me):
		return me.msg
	case notFound == nil, notFound.Error() == ErrNotFound.Error():
		return ""
	default:
		return notFound.Error()
	}
}
