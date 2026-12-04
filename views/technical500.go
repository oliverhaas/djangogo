package views

import (
	"cmp"
	"errors"
	"net/http"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/internal/reqlog"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// exceptionNames names the kinds of errors after the classes of Django's
// exceptions, the most specific kind first. The technical 500 page shows the
// name as the type of the error.
var exceptionNames = []struct {
	kind error
	name string
}{
	{ErrDisallowedRedirect, "DisallowedRedirect"},
	{ErrSuspiciousOperation, "SuspiciousOperation"},
	{files.ErrRequestDataTooBig, "RequestDataTooBig"},
	{files.ErrTooManyFieldsSent, "TooManyFieldsSent"},
	{files.ErrTooManyFilesSent, "TooManyFilesSent"},
	{ErrBadRequest, "BadRequest"},
	{files.ErrNonUTF8Form, "BadRequest"},
	{ErrPermissionDenied, "PermissionDenied"},
	{ErrNotFound, "Http404"},
	{ErrImproperlyConfigured, "ImproperlyConfigured"},
	{templates.ErrTemplateDoesNotExist, "TemplateDoesNotExist"},
}

// exceptionName returns the name of the class of Django's exception for err,
// or "" for an error of no kind of this package.
func exceptionName(err error) string {
	for _, e := range exceptionNames {
		if errors.Is(err, e.kind) {
			return e.name
		}
	}
	return ""
}

// isSuspicious reports whether err is one of Django's SuspiciousOperation
// errors, which Django logs on its django.security logger.
func isSuspicious(err error) bool {
	return errors.Is(err, ErrSuspiciousOperation) || errors.Is(err, files.ErrRequestDataTooBig) ||
		errors.Is(err, files.ErrTooManyFieldsSent) || errors.Is(err, files.ErrTooManyFilesSent)
}

// logBadRequest logs a 400 response the way Django's response_for_exception
// does: a suspicious operation as an error with its message, a multipart
// body that cannot be parsed as a warning "Bad request (Unable to parse
// request body): path", and any other error as a warning with its message and
// the path.
func logBadRequest(r *http.Request, err error) {
	if isSuspicious(err) {
		reqlog.Error(r, reqlog.Escape(err.Error()),
			"status", http.StatusBadRequest, "method", r.Method, "error", err, "error_type", exceptionName(err))
		return
	}
	if errors.Is(err, files.ErrMultiPartParser) {
		reqlog.Response(r, http.StatusBadRequest, err, "Bad request (Unable to parse request body): %s", urls.RequestPath(r))
		return
	}
	reqlog.Response(r, http.StatusBadRequest, err, "%s: %s", err.Error(), urls.RequestPath(r))
}

// technicalErrorPage writes the technical 500 page for err with status, for
// ServeError while Config.Debug is set. The page names the view of the route
// of the request as "Raised during".
func technicalErrorPage(w http.ResponseWriter, r *http.Request, err error, status int) {
	viewName := ""
	if m := urls.Match(r); m != nil {
		viewName = m.FuncPath()
	}
	middleware.TechnicalErrorPage(w, r, middleware.TechnicalError{
		Err:      err,
		Type:     exceptionName(err),
		Status:   status,
		ViewName: viewName,
		Secure:   CurrentConfig().isSecure(r),
		Template: templateInfo(err),
	})
}

// templateInfo returns where in its template err happened, for the section
// "Error during template rendering" of the technical 500 page, nil for an
// error that did not happen in a template.
func templateInfo(err error) *middleware.TemplateInfo {
	info, ok := templates.TemplateDebug(err)
	if !ok {
		return nil
	}
	// Django shows the name of the origin: the file path of a template read
	// from a directory, "<unknown source>" for a template given as a string.
	name := cmp.Or(info.Origin, info.Name, "<unknown source>")
	lines := make([]middleware.TemplateSourceLine, len(info.SourceLines))
	for i, line := range info.SourceLines {
		lines[i] = middleware.TemplateSourceLine{Number: line.Number, Text: line.Text}
	}
	return &middleware.TemplateInfo{
		Name:        name,
		Message:     info.Message,
		Line:        info.Line,
		SourceLines: lines,
		Before:      info.Before,
		During:      info.During,
		After:       info.After,
		Top:         info.Top,
		Bottom:      info.Bottom,
		Total:       info.Total,
	}
}
