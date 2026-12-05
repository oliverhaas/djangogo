package middleware

import (
	"context"
	"net/http"
)

// ExceptionReporter renders the technical 500 report, Django's
// ExceptionReporter: the page of Recover with Debug and of
// TechnicalErrorPage, and the mail of AdminEmailHandler. Set
// RecoverOptions.Reporter to use another one for every request, as Django's
// DEFAULT_EXCEPTION_REPORTER setting names a subclass, or
// WithExceptionReporter for the page of one request. The zero value renders
// the built-in report.
type ExceptionReporter struct {
	// HTML returns the HTML page of the report (get_traceback_html, or the
	// template of html_template_path). Nil means rep.HTML.
	HTML func(rep *ExceptionReport) string
	// Text returns the plain text of the report (get_traceback_text, or the
	// template of text_template_path). Nil means rep.Text.
	Text func(rep *ExceptionReport) string
}

// ExceptionReport is a technical 500 report for an ExceptionReporter, the
// data of Django's ExceptionReporter.
type ExceptionReport struct {
	// Request is the request of the error. It is nil for a record of
	// AdminEmailHandler that belongs to no request.
	Request *http.Request
	// Type names the kind of the error: the Go type of the panic value or of
	// the error, or TechnicalError.Type. It is empty for a report without an
	// error.
	Type string
	// Value is the panic value, or the message of the error or of the
	// record.
	Value string
	// Stack is the stack trace. It is empty when there is none.
	Stack string
	// ViewName names the view of the request, the row "Raised during". It is
	// empty when the view is not known.
	ViewName string
	// IsEmail reports whether AdminEmailHandler mails the report (Django's
	// is_email).
	IsEmail bool

	rep *debugReport
}

// HTML returns the built-in HTML page of the report.
func (r *ExceptionReport) HTML() string { return renderDebugPage(r.rep) }

// Text returns the built-in plain text of the report.
func (r *ExceptionReport) Text() string { return renderDebugText(r.rep) }

// html renders the HTML page of rep.
func (er ExceptionReporter) html(rep *debugReport) string {
	if er.HTML == nil {
		return renderDebugPage(rep)
	}
	return er.HTML(rep.export())
}

// text renders the plain text of rep.
func (er ExceptionReporter) text(rep *debugReport) string {
	if er.Text == nil {
		return renderDebugText(rep)
	}
	return er.Text(rep.export())
}

// export returns rep for an ExceptionReporter.
func (rep *debugReport) export() *ExceptionReport {
	return &ExceptionReport{
		Request:  rep.request,
		Type:     rep.panic.typ,
		Value:    rep.panic.value,
		Stack:    string(rep.panic.stack),
		ViewName: rep.viewName,
		IsEmail:  rep.isEmail,
		rep:      rep,
	}
}

// requestReport is what the handlers set for the technical 500 report of a
// request, the attributes of Django's request that its ExceptionReporter
// reads.
type requestReport struct {
	// sensitivePost is the mark of SensitivePostParameters
	// (sensitive_post_parameters).
	sensitivePost *sensitivePost
	// reporter renders the page (exception_reporter_class).
	reporter *ExceptionReporter
	// filter hides the sensitive values (exception_reporter_filter).
	filter *ExceptionReporterFilter
	// user returns the user for the line "USER" (user).
	user func(ctx context.Context) (string, error)
}

// requestReportKey is the context key of the requestReport of a request
// outside Recover.
type requestReportKey struct{}

// requestReportOf returns what the handlers set for the report of r, or nil:
// on the state of Recover, which keeps it for the one request as Django keeps
// the attributes of its request object, or else on r.
func requestReportOf(r *http.Request) *requestReport {
	if state, ok := r.Context().Value(technicalKey{}).(*technicalState); ok {
		return &state.request
	}
	rr, _ := r.Context().Value(requestReportKey{}).(*requestReport)
	return rr
}

// setRequestReport applies set to what the handlers set for the report of r.
// Inside Recover it changes the state of Recover and returns r. Outside it
// returns r with a changed copy.
func setRequestReport(r *http.Request, set func(*requestReport)) *http.Request {
	if state, ok := r.Context().Value(technicalKey{}).(*technicalState); ok {
		set(&state.request)
		return r
	}
	var rr requestReport
	if old, ok := r.Context().Value(requestReportKey{}).(*requestReport); ok {
		rr = *old
	}
	set(&rr)
	return r.WithContext(context.WithValue(r.Context(), requestReportKey{}, &rr))
}

// WithExceptionReporter returns r with the reporter of its technical 500
// page, in the place of RecoverOptions.Reporter, as a Django view sets
// request.exception_reporter_class. Inside Recover the page of a panic of
// the request uses it as well. AdminEmailHandler mails the report of
// RecoverOptions.Reporter, as Django's handler uses its reporter_class.
func WithExceptionReporter(r *http.Request, reporter ExceptionReporter) *http.Request {
	return setRequestReport(r, func(rr *requestReport) { rr.reporter = &reporter })
}

// WithExceptionReporterFilter returns r with the filter of its technical 500
// report, in the place of RecoverOptions.Filter, as a Django view sets
// request.exception_reporter_filter. The page and the mail of
// AdminEmailHandler use it, inside Recover for a panic of the request as
// well.
func WithExceptionReporterFilter(r *http.Request, filter ExceptionReporterFilter) *http.Request {
	return setRequestReport(r, func(rr *requestReport) { rr.filter = &filter })
}

// WithReportUser returns r with the user of the request for the line "USER"
// of its technical 500 report, Django's str(request.user). The report calls
// user with the context of its request, which carries the transaction of a
// view. Its error, as for a database that is down, shows "[unable to
// retrieve the current user]". A report of a request without a user has no
// line "USER". auth.Middleware sets the user of the session.
func WithReportUser(r *http.Request, user func(ctx context.Context) (string, error)) *http.Request {
	return setRequestReport(r, func(rr *requestReport) { rr.user = user })
}

// userString returns the user of the request for the line "USER", or "" for
// none (Django's user_str).
func (rep *debugReport) userString() string {
	if rep.request == nil || rep.user == nil {
		return ""
	}
	user, err := rep.user(rep.request.Context())
	if err != nil {
		// Django: request.user may raise OperationalError if the database
		// is unavailable, for example.
		return "[unable to retrieve the current user]"
	}
	return user
}
