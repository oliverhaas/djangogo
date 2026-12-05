package middleware

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/csp"
)

// plainTextContentType is the type of the plain text technical 500 page.
const plainTextContentType = "text/plain; charset=utf-8"

// technicalKey is the context key of the technicalState of a request.
type technicalKey struct{}

// technicalState is what Recover keeps in the context of a request with Debug,
// or with a handler of LogHandler, for TechnicalErrorPage and
// AdminEmailHandler: the recorder of the request body and the name of the
// session cookie.
type technicalState struct {
	body              *bodyRecorder
	sessionCookieName string
	useXForwardedHost bool
	// isSecure is RecoverOptions.IsSecure, for the report of AdminEmailHandler.
	isSecure func(*http.Request) bool
	// debug is RecoverOptions.Debug, which shows the values that
	// SensitivePostParameters marks.
	debug bool
	// request is what the handlers inside Recover set for the report of
	// the request.
	request requestReport
	// filter is RecoverOptions.Filter, or the default filter.
	filter ExceptionReporterFilter
	// reporter is RecoverOptions.Reporter.
	reporter ExceptionReporter
	// settings is RecoverOptions.Settings.
	settings func() map[string]any
}

// TechnicalError describes an error for TechnicalErrorPage.
type TechnicalError struct {
	// Err is the error the view returned. Nil gives Django's report without
	// an exception: the page is named "Report" and has no rows for the type
	// and the value of the error.
	Err error
	// Type names the kind of the error on the page, as "BadRequest", the
	// counterpart of the exception class. Empty means the Go type of Err.
	Type string
	// Status is the status of the response. 0 means 500.
	Status int
	// ViewName names the view that returned Err, the row "Raised during".
	// Empty leaves the row out.
	ViewName string
	// Secure reports whether the request reached the site over HTTPS (see
	// IsSecure), which makes the scheme of the URL of the request "https".
	Secure bool
	// Template is where in its template Err happened, the section "Error
	// during template rendering" of the page. Nil leaves the section out.
	// The views package fills it from templates.TemplateDebug.
	Template *TemplateInfo
}

// TemplateInfo is where in its template an error happened, Django's
// template_info, which the technical 500 page shows with the lines around
// the error.
type TemplateInfo struct {
	// Name names the template on the page: its file path for a template
	// read from a directory, as Django shows the name of the origin.
	Name string
	// Message is the message of the error.
	Message string
	// Line is the number of the line of the error, counted from 1.
	Line int
	// SourceLines are the lines around the error, each with its line break.
	SourceLines []TemplateSourceLine
	// Before, During and After split the line of the error: the text
	// before the tag that failed, the tag and the text after it.
	Before, During, After string
	// Top is the number of the first line in SourceLines, Bottom the number
	// after the last one, and Total the number of lines of the source plus
	// one.
	Top, Bottom, Total int
}

// TemplateSourceLine is a line of a template source in a TemplateInfo.
type TemplateSourceLine struct {
	// Number is the number of the line, counted from 1.
	Number int
	// Text is the line with its line break.
	Text string
}

// TechnicalErrorPage writes the technical 500 page for an error that a view
// returned, Django's technical_500_response: the page Recover with Debug
// writes for a panic, with te.Err in the place of the panic value and
// te.Status as the status. The views package writes it for a 400 and a 500
// while its Debug setting is on.
//
// The traceback is the stack of the goroutine where the page is written. The
// page shows the POST data the handler parsed, or else, inside Recover with
// Debug, the form in the recorded body. Inside Recover the session cookie is
// the one of RecoverOptions.SessionCookieName, else "sessionid". The page
// hides the POST values that SensitivePostParameters marks, unless it is
// written inside Recover with Debug.
//
// The page comes from the reporter of WithExceptionReporter, else of
// RecoverOptions.Reporter inside Recover, else the built-in one. A client
// that prefers text/plain to text/html gets the plain text page, as
// does one that accepts neither.
func TechnicalErrorPage(w http.ResponseWriter, r *http.Request, te TechnicalError) {
	report := &panicReport{what: "error", typ: te.Type}
	if te.Err != nil {
		report.value = te.Err.Error()
		report.stack = dropFrames(debug.Stack(), 2)
		if report.typ == "" {
			report.typ = fmt.Sprintf("%T", te.Err)
		}
	}
	rep := &debugReport{
		request:           r,
		panic:             report,
		sessionCookieName: "sessionid",
		viewName:          te.ViewName,
		now:               time.Now(),
		secure:            te.Secure,
		template:          te.Template,
	}
	rep.useState(r)
	status := te.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}
	clearStaleHeaders(w.Header())
	writeTechnical500(w, rep, status)
}

// useState fills in what Recover knows about the request r of rep: the
// recorded body, the session cookie, the proxy settings, Debug, the filter,
// the reporter and the settings, and what the handlers set for the report of
// r. It returns the state of Recover, or nil.
func (rep *debugReport) useState(r *http.Request) *technicalState {
	state, _ := r.Context().Value(technicalKey{}).(*technicalState)
	if state != nil {
		rep.body, rep.sessionCookieName = state.body, state.sessionCookieName
		rep.useXForwardedHost, rep.debug = state.useXForwardedHost, state.debug
		rep.filter, rep.reporter, rep.settings = state.filter, state.reporter, state.settings
	}
	rep.useRequest(requestReportOf(r))
	return state
}

// useRequest takes what the handlers set for the report of the request: the
// mark of SensitivePostParameters, the reporter, the filter and the user.
func (rep *debugReport) useRequest(rr *requestReport) {
	if rr == nil {
		return
	}
	rep.sensitivePost, rep.requestReporter, rep.user = rr.sensitivePost, rr.reporter, rr.user
	if rr.filter != nil {
		rep.filter = *rr.filter
	}
}

// filterActive reports whether the filter hides the POST values that
// SensitivePostParameters marks (Django's is_active): its IsActive, else
// without Debug.
func (rep *debugReport) filterActive() bool {
	if rep.filter.IsActive != nil {
		return rep.filter.IsActive(rep.request)
	}
	return !rep.debug
}

// writeTechnical500 writes the technical 500 page with status: the HTML page,
// or the plain text page for a client that prefers text/plain to text/html or
// accepts neither.
func writeTechnical500(w http.ResponseWriter, rep *debugReport, status int) {
	// Django's technical_500_response overrides both policies of
	// ContentSecurityPolicyMiddleware with empty ones, so that the inline
	// styles and scripts of the page run.
	w.Header().Del(csp.HeaderEnforce)
	w.Header().Del(csp.HeaderReportOnly)
	reporter := rep.reporter
	if rep.requestReporter != nil {
		reporter = *rep.requestReporter
	}
	var page string
	contentType := plainTextContentType
	if preferred, _ := PreferredType(rep.request, []string{"text/html", "text/plain"}); preferred == "text/html" {
		page, contentType = reporter.html(rep), htmlContentType
	} else {
		page = reporter.text(rep)
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = io.WriteString(w, page)
}

// dropFrames removes the first n frames of a stack trace of debug.Stack, the
// frames of the code that took it.
func dropFrames(stack []byte, n int) []byte {
	header, rest, ok := bytes.Cut(stack, []byte("\n"))
	if !ok {
		return stack
	}
	// A frame is two lines: the function and its file.
	for range 2 * n {
		if _, rest, ok = bytes.Cut(rest, []byte("\n")); !ok {
			return stack
		}
	}
	trimmed := make([]byte, 0, len(header)+1+len(rest))
	trimmed = append(trimmed, header...)
	trimmed = append(trimmed, '\n')
	return append(trimmed, rest...)
}

// renderDebugText renders the plain text technical 500 page, the counterpart
// of Django's technical_500.txt.
func renderDebugText(rep *debugReport) string {
	r, p := rep.request, rep.panic
	at := ""
	var query url.Values
	if r != nil && r.URL != nil {
		at, query = " at "+r.URL.Path, r.URL.Query()
	}
	value := p.value
	if value == "" {
		value = "No exception message supplied"
	}

	var b strings.Builder
	b.WriteString(p.title() + at + "\n")
	b.WriteString(value + "\n\n")
	if r != nil {
		b.WriteString("Request Method: " + r.Method + "\n")
		b.WriteString("Request URL: " + rep.requestURL() + "\n")
	}
	b.WriteString("Go Version: " + runtime.Version() + "\n")
	b.WriteString("Server time: " + rep.now.Format(time.RFC1123Z) + "\n")
	if t := rep.template; t != nil {
		writeTemplateText(&b, t)
	}

	// Like Django's report without frames, a report without a stack trace
	// has no traceback.
	if len(p.stack) > 0 {
		b.WriteString("\nTraceback (most recent call first):\n")
		b.WriteString(p.what + ": " + p.title() + ": " + p.value + "\n\n")
		b.Write(p.stack)
		if !bytes.HasSuffix(p.stack, []byte("\n")) {
			b.WriteByte('\n')
		}
		b.WriteString("\nException Type: " + p.title() + at + "\n")
		if p.value != "" {
			b.WriteString("Exception Value: " + p.value + "\n")
		}
	}
	if rep.viewName != "" {
		b.WriteString("Raised during: " + rep.viewName + "\n")
	}

	if r == nil {
		b.WriteString("\nRequest data not supplied\n")
	} else {
		b.WriteString("\nRequest information:\n")
		if user := rep.userString(); user != "" {
			b.WriteString("USER: " + user + "\n")
		}
		writeVarsText(&b, "GET", "No GET data", rep.formVars(query))
		post, uploads := rep.formData()
		writeVarsText(&b, "POST", "No POST data", rep.postVars(post))
		writeVarsText(&b, "FILES", "No FILES data", fileVars(uploads))
		writeVarsText(&b, "COOKIES", "No cookie data", rep.cookieVars())
		writeVarsText(&b, "Request headers", "No request headers", rep.headerVars())
	}
	if rep.settings != nil {
		writeVarsText(&b, "Settings", "No settings", rep.settingVars())
	}

	if !rep.isEmail {
		b.WriteString(debugTextFoot)
	}
	return b.String()
}

// writeTemplateText writes the section "Template error" of the plain text
// page, Django's: the line of the error shows the tag that failed between
// blanks.
func writeTemplateText(b *strings.Builder, t *TemplateInfo) {
	b.WriteString("\nTemplate error:\n")
	b.WriteString("In template " + t.Name + ", error at line " + strconv.Itoa(t.Line) + "\n")
	b.WriteString("   " + t.Message + "\n")
	for _, line := range t.SourceLines {
		b.WriteString("   " + strconv.Itoa(line.Number) + " : ")
		if line.Number == t.Line {
			b.WriteString(t.Before + " " + t.During + " " + t.After)
		} else {
			b.WriteString(line.Text)
		}
	}
	if !strings.HasSuffix(b.String(), "\n") {
		b.WriteByte('\n')
	}
}

// writeVarsText writes one section of the request information of the plain
// text page: its title and a line "name = value" for each row, or the text for
// an empty section.
func writeVarsText(b *strings.Builder, title, empty string, vars []debugVar) {
	b.WriteString("\n" + title + ":")
	if len(vars) == 0 {
		b.WriteString(" " + empty + "\n")
		return
	}
	for _, v := range vars {
		b.WriteString("\n" + v.name + " = " + v.value)
	}
	b.WriteString("\n")
}

// debugTextFoot closes the plain text page with Django's explanation of why
// it is shown, in the terms of the Debug option.
const debugTextFoot = `
You’re seeing this error because you have Debug: true in your
Djan-Go-Go settings. Change that to false, and Djan-Go-Go will
display a standard page generated by the handler for this status code.
`
