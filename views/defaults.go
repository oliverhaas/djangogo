package views

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// Default template names of the error views, as in django/views/defaults.py.
const (
	error404TemplateName = "404.html"
	error403TemplateName = "403.html"
	error400TemplateName = "400.html"
	error500TemplateName = "500.html"
)

// defaultErrorPage returns Django's ERROR_PAGE_TEMPLATE filled with title and
// details. Both arguments are fixed strings, never request data, so the page
// needs no escaping.
func defaultErrorPage(title, details string) string {
	return fmt.Sprintf(`
<!doctype html>
<html lang="en">
<head>
  <title>%[1]s</title>
</head>
<body>
  <h1>%[1]s</h1><p>%[2]s</p>
</body>
</html>
`, title, details)
}

// writeHTML writes body as an HTML response with the given status.
func writeHTML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// isTemplateMissing reports whether err, returned by the engine for the
// template name, says that this very template could not be found. A template
// that exists but extends or includes a missing one does not count: that is a
// defect of the template and must surface as an error.
func isTemplateMissing(err error, name string) bool {
	var missing *templates.TemplateDoesNotExist
	return errors.As(err, &missing) && missing.Name == name
}

// errorPage renders an error template for the request, or falls back to
// Django's default body when the default template of that status is not
// provided by the project. A missing custom template (templateName set by the
// caller) is an error, as it is in Django. Nothing is written when an error is
// returned. With withRequest unset the template is rendered without context
// processors, which keeps the 500 page independent of request state.
func errorPage(
	w http.ResponseWriter, r *http.Request, e *templates.Engine,
	status int, templateName, defaultName string, ctx map[string]any,
	withRequest bool, fallback string,
) error {
	name := templateName
	if name == "" {
		name = defaultName
	}
	if e == nil {
		if templateName != "" {
			return fmt.Errorf("%w: %s (no template engine)", ErrTemplateDoesNotExist, name)
		}
		writeHTML(w, status, fallback)
		return nil
	}
	var (
		body string
		err  error
	)
	if withRequest {
		body, err = e.RenderRequest(r, name, ctx)
	} else {
		body, err = e.Render(name, ctx)
	}
	switch {
	case err == nil:
		writeHTML(w, status, body)
		return nil
	case isTemplateMissing(err, name) && templateName == "":
		writeHTML(w, status, fallback)
		return nil
	case isTemplateMissing(err, name):
		return fmt.Errorf("%w: %s", ErrTemplateDoesNotExist, name)
	default:
		return err
	}
}

// NotFoundPage writes the 404 response, Django's page_not_found view. It
// renders templateName ("" means 404.html) with the context
//
//	request_path  the request path, percent-quoted against content injection
//	exception     the message of the NotFound error, else "Resolver404" for a
//	              *urls.Resolver404 and "Http404" for any other error
//
// and falls back to Django's default "Not Found" body when the project has no
// 404.html. A missing custom template is an error (ErrTemplateDoesNotExist).
// Nothing is written when an error is returned.
func NotFoundPage(w http.ResponseWriter, r *http.Request, e *templates.Engine, err error, templateName string) error {
	ctx := map[string]any{
		"request_path": quotePath(urls.RequestPath(r)),
		"exception":    exceptionMessage(err, notFoundName(err)),
	}
	return errorPage(w, r, e, http.StatusNotFound, templateName, error404TemplateName, ctx, true,
		defaultErrorPage("Not Found", "The requested resource was not found on this server."))
}

// notFoundName returns the name of the class of Django's exception for err:
// Resolver404 for a *urls.Resolver404, else Http404.
func notFoundName(err error) string {
	if errors.Is(err, urls.ErrResolver404) {
		return "Resolver404"
	}
	return "Http404"
}

// PermissionDeniedPage writes the 403 response, Django's permission_denied
// view. It renders templateName ("" means 403.html) with the context
//
//	exception  the message of the PermissionDenied error, or "" without one
//
// and falls back to Django's default "403 Forbidden" body when the project has
// no 403.html. A missing custom template is an error.
func PermissionDeniedPage(w http.ResponseWriter, r *http.Request, e *templates.Engine, err error, templateName string) error {
	ctx := map[string]any{"exception": exceptionMessage(err, "")}
	return errorPage(w, r, e, http.StatusForbidden, templateName, error403TemplateName, ctx, true,
		defaultErrorPage("403 Forbidden", ""))
}

// BadRequestPage writes the 400 response, Django's bad_request view. It
// renders templateName ("" means 400.html) and falls back to Django's default
// "Bad Request (400)" body. The error is deliberately not passed to the
// template, so no detail of a suspicious request is disclosed. A missing
// custom template is an error.
func BadRequestPage(w http.ResponseWriter, r *http.Request, e *templates.Engine, _ error, templateName string) error {
	return errorPage(w, r, e, http.StatusBadRequest, templateName, error400TemplateName, nil, true,
		defaultErrorPage("Bad Request (400)", ""))
}

// ServerErrorPage writes the 500 response, Django's server_error view. It
// renders templateName ("" means 500.html) with an empty context and without
// context processors, as Django does, so the page still renders when request
// state is what broke. It falls back to Django's default "Server Error (500)"
// body. A missing custom template is an error.
func ServerErrorPage(w http.ResponseWriter, r *http.Request, e *templates.Engine, templateName string) error {
	return errorPage(w, r, e, http.StatusInternalServerError, templateName, error500TemplateName, nil, false,
		defaultErrorPage("Server Error (500)", ""))
}

// quotePath percent-encodes a URL path like Python's urllib.parse.quote with
// its default safe set: ASCII letters, digits and "_.-~/" stay, every other
// byte becomes %XX. A byte that is not part of valid UTF-8 is first the text
// %XX, as Django's request.path has it (repercent_broken_unicode), so it
// becomes %25XX.
func quotePath(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); {
		size := 1
		if p[i] >= utf8.RuneSelf {
			var r rune
			if r, size = utf8.DecodeRuneInString(p[i:]); r == utf8.RuneError && size == 1 {
				b.WriteString("%25")
				writeHexByte(&b, p[i])
				i++
				continue
			}
		}
		for _, c := range []byte(p[i : i+size]) {
			switch {
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
				c == '_', c == '.', c == '-', c == '~', c == '/':
				b.WriteByte(c)
			default:
				b.WriteByte('%')
				writeHexByte(&b, c)
			}
		}
		i += size
	}
	return b.String()
}

// writeHexByte writes c as two upper-case hex digits.
func writeHexByte(b *strings.Builder, c byte) {
	const upperHex = "0123456789ABCDEF"
	b.WriteByte(upperHex[c>>4])
	b.WriteByte(upperHex[c&0x0f])
}
