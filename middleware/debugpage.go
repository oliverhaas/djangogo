package middleware

import (
	"bytes"
	"context"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/files"
)

// cleansedSubstitute is what the technical 500 page shows in the place of a
// sensitive value (SafeExceptionReporterFilter.cleansed_substitute).
const cleansedSubstitute = "********************"

// debugBodyLimit bounds how much of a request body is kept and read for the
// POST section of the technical 500 page.
const debugBodyLimit = 1 << 20

// debugReport is everything the technical 500 page shows.
type debugReport struct {
	// request is the request as the wrapped handler got it.
	request *http.Request
	// body recorded what the handler read of the request body. It is nil when
	// the body is not a form.
	body *bodyRecorder
	// panic describes the panic.
	panic *panicReport
	// sessionCookieName is the cookie whose value is never shown.
	sessionCookieName string
	// viewName names the view, the row "Raised during". Empty leaves the row
	// out.
	viewName string
	// now is the server time shown on the page.
	now time.Time
	// secure reports whether the request reached the site over HTTPS, which
	// makes the scheme of the URL of the request "https".
	secure bool
	// useXForwardedHost makes the URL of the request show the X-Forwarded-Host
	// header over Host when no AllowedHosts middleware validated the host.
	useXForwardedHost bool
	// isEmail leaves out the explanation of Debug, for the report that
	// AdminEmailHandler mails (Django's is_email).
	isEmail bool
	// debug is the Debug option of Recover, under which the default filter
	// is not active.
	debug bool
	// sensitivePost is the mark of SensitivePostParameters.
	sensitivePost *sensitivePost
	// filter hides the sensitive values.
	filter ExceptionReporterFilter
	// reporter renders the report: RecoverOptions.Reporter.
	reporter ExceptionReporter
	// requestReporter is the reporter of WithExceptionReporter, which renders
	// the page in the place of reporter.
	requestReporter *ExceptionReporter
	// user returns the user of the request, the line "USER". Nil leaves the
	// line out.
	user func(ctx context.Context) (string, error)
	// settings returns the settings of the section "Settings". Nil leaves the
	// section out.
	settings func() map[string]any
	// template is where in its template the error happened. Nil leaves the
	// section "Error during template rendering" out.
	template *TemplateInfo
}

// debugVar is one row of a table of the page: a name and the text shown as its
// value.
type debugVar struct {
	name, value string
}

// bodyRecorder is a request body that keeps a copy of what is read from it, up
// to debugBodyLimit bytes. A handler consumes the body, and the technical 500
// page shows the POST data afterwards.
type bodyRecorder struct {
	io.ReadCloser
	// data is the start of the body, as far as it was read.
	data []byte
}

// Read reads from the body and keeps a copy.
func (b *bodyRecorder) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if room := debugBodyLimit - len(b.data); room > 0 {
		b.data = append(b.data, p[:min(n, room)]...)
	}
	return n, err
}

// recordBody returns a copy of the request whose body is recorded, and the
// recorder. A request without a URL-encoded or multipart form as its body is
// returned as it is, with a nil recorder.
func recordBody(r *http.Request) (*http.Request, *bodyRecorder) {
	if r.Body == nil || r.Body == http.NoBody {
		return r, nil
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || (mediaType != "application/x-www-form-urlencoded" && mediaType != "multipart/form-data") {
		return r, nil
	}
	recorder := &bodyRecorder{ReadCloser: r.Body}
	// WithContext makes the shallow copy. The request of the caller keeps its
	// own body.
	inner := r.WithContext(r.Context())
	inner.Body = recorder
	return inner, recorder
}

// formData returns the POST data and the uploaded files of the request,
// Django's request.POST and request.FILES: the form the handler parsed, or
// else the form in the recorded body. The recorded body is parsed when its
// Content-Type is application/x-www-form-urlencoded or multipart/form-data,
// as Django parses it, and the part of it the handler did not read is read
// first, as far as the limit allows. A file is described by its name and
// content type; its content is never shown.
func (rep *debugReport) formData() (values url.Values, uploads map[string][]string) {
	r := rep.request
	if values, uploads, ok := files.ParsedForm(r); ok {
		return values, uploadedFiles(uploads)
	}
	if rep.body == nil {
		return nil, nil
	}
	if room := int64(debugBodyLimit - len(rep.body.data)); room > 0 {
		// An error leaves the form incomplete, which is all it can do.
		_, _ = io.Copy(io.Discard, io.LimitReader(rep.body, room))
	}
	mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch mediaType {
	case "application/x-www-form-urlencoded":
		// A form cut off at the limit gives an error and the values before
		// it.
		values, _ = url.ParseQuery(string(rep.body.data))
		return values, nil
	case "multipart/form-data":
		return parseMultipart(rep.body.data, params["boundary"])
	}
	return nil, nil
}

// uploadedFiles describes the uploaded files of a parsed form.
func uploadedFiles(uploads files.UploadedFiles) map[string][]string {
	if len(uploads) == 0 {
		return nil
	}
	described := make(map[string][]string, len(uploads))
	for name, list := range uploads {
		for _, f := range list {
			described[name] = append(described[name], uploadedFileRepr(f.Name, f.ContentType))
		}
	}
	return described
}

// parseMultipart parses a recorded multipart body into its values and the
// descriptions of its files. A body cut off at the limit gives the parts
// before the cut.
func parseMultipart(data []byte, boundary string) (url.Values, map[string][]string) {
	if boundary == "" {
		return nil, nil
	}
	values := url.Values{}
	uploads := map[string][]string{}
	mr := multipart.NewReader(bytes.NewReader(data), boundary)
	for {
		part, err := mr.NextPart()
		if err != nil {
			return values, uploads
		}
		name := part.FormName()
		switch {
		case name == "":
		case part.FileName() != "":
			uploads[name] = append(uploads[name], uploadedFileRepr(part.FileName(), part.Header.Get("Content-Type")))
		default:
			value, err := io.ReadAll(part)
			if err != nil {
				return values, uploads
			}
			values[name] = append(values[name], string(value))
		}
	}
}

// uploadedFileRepr is the Python repr of Django's UploadedFile, which the
// FILES section shows: "<UploadedFile: name (content type)>".
func uploadedFileRepr(name, contentType string) string {
	return "<UploadedFile: " + name + " (" + contentType + ")>"
}

// fileVars returns the rows of the FILES section, sorted by name. A field
// with more than one file shows the list of them.
func fileVars(uploads map[string][]string) []debugVar {
	vars := make([]debugVar, 0, len(uploads))
	for _, name := range slices.Sorted(maps.Keys(uploads)) {
		value := uploads[name][0]
		if len(uploads[name]) > 1 {
			value = "[" + strings.Join(uploads[name], ", ") + "]"
		}
		vars = append(vars, debugVar{name, value})
	}
	return vars
}

// reprValues formats the values of one name the way the page shows them: the
// Python repr of the value, or of the list when there is more than one.
func reprValues(values []string) string {
	if len(values) == 1 {
		return pyRepr(values[0])
	}
	reprs := make([]string, len(values))
	for i, value := range values {
		reprs[i] = pyRepr(value)
	}
	return "[" + strings.Join(reprs, ", ") + "]"
}

// cleanse returns the text shown for a value: the value itself, or the
// substitute of the filter when hidden is set.
func (rep *debugReport) cleanse(hidden bool, value string) string {
	if hidden {
		return pyRepr(rep.filter.substitute())
	}
	return value
}

// formVars returns the rows of GET or POST data, sorted by name.
func (rep *debugReport) formVars(values url.Values) []debugVar {
	vars := make([]debugVar, 0, len(values))
	for _, name := range slices.Sorted(maps.Keys(values)) {
		vars = append(vars, debugVar{name, rep.cleanse(rep.filter.hidden(name), reprValues(values[name]))})
	}
	return vars
}

// settingVars returns the rows of the section "Settings", sorted by name,
// with the sensitive values cleansed.
func (rep *debugReport) settingVars() []debugVar {
	settings := rep.filter.SafeSettings(rep.settings())
	vars := make([]debugVar, 0, len(settings))
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		vars = append(vars, debugVar{name, settingRepr(settings[name])})
	}
	return vars
}

// cookieVars returns the rows of the cookies, in the order of the request.
func (rep *debugReport) cookieVars() []debugVar {
	cookies := rep.request.Cookies()
	vars := make([]debugVar, 0, len(cookies))
	for _, cookie := range cookies {
		hidden := cookie.Name == rep.sessionCookieName || rep.filter.hidden(cookie.Name)
		vars = append(vars, debugVar{cookie.Name, rep.cleanse(hidden, pyRepr(cookie.Value))})
	}
	return vars
}

// headerVars returns the rows of the request headers, sorted by name. The Host
// header, which net/http keeps apart, is among them. Whether a header is
// sensitive is decided on its name in Django's META spelling, which makes the
// Cookie header (HTTP_COOKIE) one of them.
func (rep *debugReport) headerVars() []debugVar {
	r := rep.request
	headers := make(map[string]string, len(r.Header)+1)
	for name, values := range r.Header {
		headers[name] = strings.Join(values, ", ")
	}
	if r.Host != "" {
		headers["Host"] = r.Host
	}

	vars := make([]debugVar, 0, len(headers))
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		meta := "HTTP_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
		vars = append(vars, debugVar{name, rep.cleanse(rep.filter.hidden(meta), pyRepr(headers[name]))})
	}
	return vars
}

// requestURL returns the URL of the request for the page, Django's
// _get_raw_insecure_uri: the scheme, "https" when rep.secure is set, the host,
// and the request target. The host is the one AllowedHosts validated, else the
// host as the client or the proxy sent it: the X-Forwarded-Host header with
// rep.useXForwardedHost, else the Host header. The values of sensitive query
// parameters are replaced.
func (rep *debugReport) requestURL() string {
	r := rep.request
	target := r.RequestURI
	if target == "" && r.URL != nil {
		// A request that was not read from a connection has no RequestURI.
		target = r.URL.RequestURI()
	}
	if path, query, found := strings.Cut(target, "?"); found {
		target = path + "?" + rep.filter.cleanseRawQuery(query)
	}
	if !strings.HasPrefix(target, "/") {
		// The target of a proxy request is a URL of its own.
		return target
	}
	scheme := "http"
	if rep.secure {
		scheme = "https"
	}
	host, ok := ValidatedHost(r)
	if !ok {
		host = rawHost(r, rep.useXForwardedHost)
	}
	return scheme + "://" + host + target
}

// cleanseRawQuery replaces the values of the sensitive parameters of a raw
// query string and leaves everything else as it was sent.
func (f ExceptionReporterFilter) cleanseRawQuery(query string) string {
	params := strings.Split(query, "&")
	for i, param := range params {
		key, _, _ := strings.Cut(param, "=")
		name, err := url.QueryUnescape(key)
		if err != nil {
			name = key
		}
		if f.hidden(name) {
			params[i] = key + "=" + f.substitute()
		}
	}
	return strings.Join(params, "&")
}

// renderDebugPage renders the technical 500 page, the counterpart of Django's
// technical_500.html. Every value that comes from the request or the panic is
// HTML-escaped.
func renderDebugPage(rep *debugReport) string {
	r, p := rep.request, rep.panic
	heading := escapeHTML(p.title())
	var query url.Values
	if r != nil && r.URL != nil {
		heading = escapeHTML(p.title() + " at " + r.URL.Path)
		query = r.URL.Query()
	}
	value := escapeHTML(p.value)

	var b strings.Builder
	b.WriteString(debugPageHead)
	b.WriteString("  <title>" + heading + "</title>\n")
	b.WriteString(debugPageStyle)
	b.WriteString("</head>\n<body>\n<header id=\"summary\">\n")
	b.WriteString("  <h1>" + heading + "</h1>\n")
	if value != "" {
		b.WriteString(`  <pre class="exception_value">` + value + "</pre>\n")
	} else {
		b.WriteString(`  <pre class="exception_value">No exception message supplied</pre>` + "\n")
	}

	b.WriteString("  <table class=\"meta\">\n")
	if r != nil {
		writeMetaRow(&b, "Request Method:", escapeHTML(r.Method))
		writeMetaRow(&b, "Request URL:", escapeHTML(rep.requestURL()))
	}
	// Like Django's page, a report without an error has neither row.
	if p.typ != "" {
		writeMetaRow(&b, "Exception Type:", escapeHTML(p.typ))
		if value != "" {
			writeMetaRow(&b, "Exception Value:", "<pre>"+value+"</pre>")
		}
	}
	if p.function != "" {
		writeMetaRow(&b, "Exception Location:", `<span class="fname">`+escapeHTML(p.file)+
			"</span>, line "+strconv.Itoa(p.line)+", in "+escapeHTML(p.function))
	}
	if rep.viewName != "" {
		writeMetaRow(&b, "Raised during:", escapeHTML(rep.viewName))
	}
	writeMetaRow(&b, "Go Version:", escapeHTML(runtime.Version()))
	writeMetaRow(&b, "Server time:", escapeHTML(rep.now.Format(time.RFC1123Z)))
	b.WriteString("  </table>\n</header>\n\n<main id=\"info\">\n")
	if rep.template != nil {
		writeTemplateSection(&b, rep.template)
	}

	// Django's report has a traceback for an error or a message, with the
	// frame "Traceback: None" when there is no stack, and none without both.
	if len(p.stack) > 0 || p.typ != "" || p.value != "" {
		stack := string(p.stack)
		if stack == "" {
			stack = "Traceback: None"
		}
		b.WriteString("<div id=\"traceback\">\n")
		b.WriteString("  <h2>Traceback <span class=\"commands\">(most recent call first)</span></h2>\n")
		b.WriteString("  <pre>" + escapeHTML(p.what+": "+p.title()+": "+p.value+"\n\n"+stack) + "</pre>\n")
		b.WriteString("</div>\n\n")
	}

	b.WriteString("<div id=\"requestinfo\">\n  <h2>Request information</h2>\n\n")
	if r != nil {
		if user := rep.userString(); user != "" {
			b.WriteString("  <h3 id=\"user-info\">USER</h3>\n  <p>" + escapeHTML(user) + "</p>\n\n")
		}
		writeVarsSection(&b, "get-info", "GET", "No GET data", rep.formVars(query))
		post, uploads := rep.formData()
		writeVarsSection(&b, "post-info", "POST", "No POST data", rep.postVars(post))
		writeVarsSection(&b, "files-info", "FILES", "No FILES data", fileVars(uploads))
		writeVarsSection(&b, "cookie-info", "COOKIES", "No cookie data", rep.cookieVars())
		writeVarsSection(&b, "meta-info", "Request headers", "No request headers", rep.headerVars())
	} else {
		b.WriteString("  <p>Request data not supplied</p>\n")
	}
	if rep.settings != nil {
		b.WriteString("  <h3 id=\"settings-info\">Settings</h3>\n")
		b.WriteString(strings.Replace(debugTableHead, "Variable", "Setting", 1))
		writeVarRows(&b, rep.settingVars())
	}
	b.WriteString("</div>\n</main>\n\n")

	if rep.isEmail {
		b.WriteString(debugPageEnd)
	} else {
		b.WriteString(debugPageFoot)
	}
	return b.String()
}

// writeTemplateSection writes the section "Error during template rendering",
// Django's: the lines around the error, with the tag that failed
// highlighted.
func writeTemplateSection(b *strings.Builder, t *TemplateInfo) {
	// Django marks the table "cut-top" whenever top is set, which it always
	// is; here the class says that lines above the first one were left
	// out.
	class := "source"
	if t.Top > 1 {
		class += " cut-top"
	}
	if t.Bottom != t.Total {
		class += " cut-bottom"
	}
	b.WriteString("<div id=\"template\">\n")
	b.WriteString("  <h2>Error during template rendering</h2>\n")
	b.WriteString("  <p>In template <code>" + escapeHTML(t.Name) + "</code>, error at line <strong>" +
		strconv.Itoa(t.Line) + "</strong></p>\n")
	b.WriteString("  <h3>" + escapeHTML(t.Message) + "</h3>\n")
	b.WriteString("  <table class=\"" + class + "\">\n")
	for _, line := range t.SourceLines {
		num := strconv.Itoa(line.Number)
		if line.Number == t.Line {
			b.WriteString("    <tr class=\"error\"><th scope=\"row\">" + num + "</th><td>" + escapeHTML(t.Before) +
				`<span class="specific">` + escapeHTML(t.During) + "</span>" + escapeHTML(t.After) + "</td></tr>\n")
		} else {
			b.WriteString("    <tr><th scope=\"row\">" + num + "</th><td>" + escapeHTML(line.Text) + "</td></tr>\n")
		}
	}
	b.WriteString("  </table>\n</div>\n\n")
}

// writeMetaRow writes one row of the summary table. value is HTML.
func writeMetaRow(b *strings.Builder, label, value string) {
	b.WriteString("    <tr><th scope=\"row\">" + label + "</th><td>" + value + "</td></tr>\n")
}

// writeVarsSection writes one section of the request information: its heading
// and the table of its rows, or the text for an empty section.
func writeVarsSection(b *strings.Builder, id, title, empty string, vars []debugVar) {
	b.WriteString("  <h3 id=\"" + id + "\">" + title + "</h3>\n")
	if len(vars) == 0 {
		b.WriteString("  <p>" + empty + "</p>\n\n")
		return
	}
	b.WriteString(debugTableHead)
	writeVarRows(b, vars)
}

// writeVarRows writes the rows of a table of the request information or the
// settings, and closes the table.
func writeVarRows(b *strings.Builder, vars []debugVar) {
	for _, v := range vars {
		b.WriteString("      <tr><td>" + escapeHTML(v.name) + `</td><td class="code"><pre>` +
			escapeHTML(v.value) + "</pre></td></tr>\n")
	}
	b.WriteString("    </tbody>\n  </table>\n\n")
}

// debugPageHead opens the technical 500 page, up to the title.
const debugPageHead = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta http-equiv="content-type" content="text/html; charset=utf-8">
  <meta name="color-scheme" content="light dark">
  <meta name="robots" content="NONE,NOARCHIVE">
`

// debugPageStyle is the style sheet of the page, the rules of Django's
// technical_500.html for the elements this page has.
const debugPageStyle = `  <style>
    html * { padding:0; margin:0; }
    body * { padding:10px 20px; }
    body * * { padding:0; }
    body { font-family: sans-serif; background-color: light-dark(#fff, #121212); color: light-dark(#000, #e0e0e0); }
    body > header, body > main, body > footer { border-bottom:1px solid light-dark(#ddd, #444); }
    h1 { font-weight:normal; }
    h2 { margin-bottom:.8em; }
    h3 { margin:1em 0 .5em 0; }
    code, pre { font-size: 100%; white-space: pre-wrap; word-break: break-word; }
    table { border:1px solid light-dark(#ccc, #444); border-collapse: collapse; width:100%; background: light-dark(white, #1e1e1e); }
    tbody td, tbody th { vertical-align:top; padding:2px 3px; }
    thead th {
      padding:1px 6px 1px 3px; background: light-dark(#fefefe, #2a2a2a); text-align:left;
      font-weight:normal; font-size: 0.6875rem; border:1px solid light-dark(#ddd, #444);
    }
    tbody th { width:12em; text-align:right; color: light-dark(#666, #aaa); padding-right:.5em; }
    table.req td { font-family:monospace; }
    table td.code { width:100%; }
    table td.code pre { overflow:hidden; }
    table.source th { color: light-dark(#666, #aaa); }
    table.source td { font-family:monospace; white-space:pre; border-bottom:1px solid light-dark(#eee, #333); }
    #summary { background: light-dark(#ffc, #2b2b2b); }
    #info { padding: 0; }
    #info > * { padding:10px 20px; }
    #explanation { background: light-dark(#eee, #1f1f1f); }
    #template { background: light-dark(#f6f6f6, #1e1e1e); }
    #traceback { background: light-dark(#eee, #121212); }
    #traceback pre { font-family:monospace; }
    #requestinfo { background: light-dark(#f6f6f6, #1e1e1e); padding-left:120px; }
    #summary table { border:none; background:transparent; }
    #requestinfo h2, #requestinfo h3 { position:relative; margin-left:-100px; }
    #requestinfo h3 { margin-bottom:-1em; }
    .error { background: light-dark(#ffc, #3a3a1e); }
    .specific { color: light-dark(#cc3300, #ff7043); font-weight:bold; }
    h2 span.commands { font-size: 0.7rem; font-weight:normal; }
    pre.exception_value { font-family: sans-serif; color: light-dark(#575757, #e0e0e0); font-size: 1.5rem; margin: 10px 0 10px 0; }
    .fname { user-select: all; }
    code { color: light-dark(#000, #e0e0e0); }
  </style>
`

// debugTableHead opens a table of the request information.
const debugTableHead = `  <table class="req">
    <thead>
      <tr>
        <th scope="col">Variable</th>
        <th scope="col">Value</th>
      </tr>
    </thead>
    <tbody>
`

// debugPageFoot closes the page with Django's explanation of why it is shown,
// in the terms of the Debug option.
const debugPageFoot = `<footer id="explanation">
  <p>
    You’re seeing this error because you have <code>Debug: true</code> in your
    Djan-Go-Go settings. Change that to <code>false</code>, and Djan-Go-Go will
    display a standard page generated by the handler for this status code.
  </p>
</footer>
` + debugPageEnd

// debugPageEnd closes the page.
const debugPageEnd = `</body>
</html>
`
