package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/oliverhaas/djangogo/internal/reqlog"
	"github.com/oliverhaas/djangogo/mail"
	"github.com/oliverhaas/djangogo/urls"
)

// reportKey is the context key of the debugReport of a panic, which Recover
// passes to the handlers of LogHandler with the record of the panic.
type reportKey struct{}

// LogHandler sends the log records of each request to h as well as to the
// default slog logger: the responses that LogResponses and the views log, the
// panics that Recover catches, the hosts that AllowedHosts rejects, and the
// suspicious operations of the views. It is how the records of a request reach
// an AdminEmailHandler, as Django's django logger passes them to its
// mail_admins handler. Recover writes the record of a panic to its Log writer
// and to h, not to the default slog logger.
//
// Put LogHandler outside LogResponses and Recover. Several LogHandler
// middlewares add their handlers to the same request.
func LogHandler(h slog.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, reqlog.WithHandler(r, h))
		})
	}
}

// AdminEmailHandler is a slog.Handler that mails each record to the Admins of
// the mail settings, Django's django.utils.log.AdminEmailHandler. The
// subject is the level and the message, "ERROR: message", and for the record
// of a request "ERROR (EXTERNAL IP): message", or "internal IP" when the
// request comes from one of InternalIPs. The mail package adds the
// SubjectPrefix setting. Line breaks in the subject are escaped.
//
// The body is the message and the plain text technical 500 report of the
// record: the panic and its stack trace for a record of Recover, else the
// error of the attribute "error", named by the attribute "error_type" when
// there is one, and the request with its GET and POST data, files, cookies
// and headers. Sensitive values are hidden as on the technical 500
// page. A record that does not belong to a request (see LogHandler) has no
// request data.
//
// Handle sends nothing when the Admins setting is empty and SendMail is nil,
// and it never reports a failure to send. The mail is sent before Handle
// returns, so a slow mail server slows down the response.
type AdminEmailHandler struct {
	// Level is the lowest level that is mailed. Nil means slog.LevelError.
	Level slog.Leveler
	// IncludeHTML attaches the technical 500 page as the HTML alternative
	// of the mail (Django's include_html).
	IncludeHTML bool
	// InternalIPs are the addresses of the peers whose requests are
	// "internal" in the subject (Django's INTERNAL_IPS).
	InternalIPs []string
	// EmailBackend names the mail backend, as mail.WithBackend does
	// (Django's email_backend). Empty means the Backend setting.
	EmailBackend string
	// Report returns the plain text and the HTML of the report of a record
	// (Django's reporter_class). r is nil for a record without a request.
	// Nil means the technical 500 report.
	Report func(ctx context.Context, r *http.Request, rec slog.Record) (text, html string)
	// SendMail sends the mail (Django's send_mail method). The options
	// carry the connection of EmailBackend, which ignores errors
	// (mail.FailSilently), and the HTML alternative. Nil means
	// mail.MailAdmins.
	SendMail func(subject, message string, opts ...mail.Option) error

	// attrs are the attributes of WithAttrs.
	attrs []slog.Attr
}

// Enabled reports whether a record of the level is mailed.
func (h *AdminEmailHandler) Enabled(_ context.Context, level slog.Level) bool {
	minLevel := slog.LevelError
	if h.Level != nil {
		minLevel = h.Level.Level()
	}
	return level >= minLevel
}

// WithAttrs returns a handler that adds attrs to each record.
func (h *AdminEmailHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append(slices.Clip(h.attrs), attrs...)
	return &c
}

// WithGroup returns h: the mail does not show the attributes in groups.
func (h *AdminEmailHandler) WithGroup(string) slog.Handler { return h }

// Handle mails the record.
func (h *AdminEmailHandler) Handle(ctx context.Context, rec slog.Record) error {
	send := h.SendMail
	if send == nil {
		if len(mail.CurrentConfig().Admins) == 0 {
			return nil
		}
		send = mail.MailAdmins
	}
	r := reqlog.Request(ctx)
	subject := rec.Level.String() + ": " + rec.Message
	if r != nil {
		where := "EXTERNAL"
		if slices.Contains(h.InternalIPs, remoteAddr(r)) {
			where = "internal"
		}
		subject = fmt.Sprintf("%s (%s IP): %s", rec.Level, where, rec.Message)
	}
	subject = strings.NewReplacer("\n", `\n`, "\r", `\r`).Replace(subject)

	report := h.Report
	if report == nil {
		report = h.technicalReport
	}
	text, html := report(ctx, r, rec)
	opts := []mail.Option{mail.FailSilently()}
	conn, err := h.connection()
	if err != nil {
		// Like Django's handler, Handle does not report a failure to send.
		return nil //nolint:nilerr // see above
	}
	opts = append(opts, mail.WithConnection(conn))
	if h.IncludeHTML {
		opts = append(opts, mail.WithHTML(html))
	}
	_ = send(subject, rec.Message+"\n\n"+text, opts...)
	return nil
}

// connection returns the backend of the mail, Django's
// AdminEmailHandler.connection: EmailBackend, or the Backend setting, with
// mail.FailSilently.
func (h *AdminEmailHandler) connection() (mail.Backend, error) {
	opts := []mail.Option{mail.FailSilently()}
	if h.EmailBackend != "" {
		opts = append(opts, mail.WithBackend(h.EmailBackend))
	}
	return mail.NewConnection(opts...)
}

// technicalReport returns the technical 500 report of a record as plain text
// and as HTML, for mail (Django's ExceptionReporter with is_email).
func (h *AdminEmailHandler) technicalReport(ctx context.Context, r *http.Request, rec slog.Record) (text, html string) {
	rep, ok := ctx.Value(reportKey{}).(*debugReport)
	if !ok {
		rep = h.recordReport(r, rec)
	}
	email := *rep
	email.isEmail = true
	return renderDebugText(&email), renderDebugPage(&email)
}

// recordReport describes a record that does not come from Recover: its
// error, or else its message, and its request.
func (h *AdminEmailHandler) recordReport(r *http.Request, rec slog.Record) *debugReport {
	// Without an error Django's report has no exception: its type reads
	// "Report" and its value is the message.
	p := &panicReport{what: "error", typ: "Report", value: rec.Message}
	typ := ""
	read := func(a slog.Attr) bool {
		switch v := a.Value.Any().(type) {
		case error:
			if a.Key == "error" {
				p.typ, p.value = fmt.Sprintf("%T", v), v.Error()
			}
		case string:
			if a.Key == "error_type" {
				typ = v
			}
		}
		return true
	}
	for _, a := range h.attrs {
		read(a)
	}
	rec.Attrs(read)
	if typ != "" && p.typ != "Report" {
		p.typ = typ
	}

	rep := &debugReport{request: r, panic: p, sessionCookieName: "sessionid", now: time.Now()}
	if r == nil {
		return rep
	}
	rep.secure = r.TLS != nil
	if state, ok := r.Context().Value(technicalKey{}).(*technicalState); ok {
		rep.body, rep.sessionCookieName = state.body, state.sessionCookieName
		rep.useXForwardedHost = state.useXForwardedHost
		if state.isSecure != nil {
			rep.secure = state.isSecure(r)
		}
	}
	if m := urls.Match(r); m != nil {
		rep.viewName = m.FuncPath()
	}
	return rep
}
