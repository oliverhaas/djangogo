package views

import (
	_ "embed" // the built-in page of the CSRF failure view
	"net/http"

	"github.com/oliverhaas/djangogo/csrf"
	"github.com/oliverhaas/djangogo/templates"
)

// CSRFFailureTemplateName is the template of the project that CSRFFailurePage
// renders by default, Django's CSRF_FAILURE_TEMPLATE_NAME.
const CSRFFailureTemplateName = "403_csrf.html"

// csrfDocsVersion is the version of the Django documentation that the help
// section of the built-in page links to, Django's get_docs_version().
const csrfDocsVersion = "6.0"

// csrf403Template is Django's django/views/templates/csrf_403.html.
//
//go:embed templates/csrf_403.html
var csrf403Template string

// CSRFFailurePage writes the 403 response to a request that the CSRF
// middleware rejected, Django's csrf_failure view (the default
// CSRF_FAILURE_VIEW). It renders templateName ("" means 403_csrf.html) for the
// request with the context
//
//	title, main                  the heading and the message of the page
//	reason                       the reason of the rejection, a csrf.Reason* text
//	no_referer, no_cookie        whether reason is csrf.ReasonNoReferer or csrf.ReasonNoCSRFCookie
//	no_referer1 to no_referer3   the help texts for a missing Referer header
//	no_cookie1, no_cookie2       the help texts for a missing CSRF cookie
//	DEBUG                        debug, which shows the reason and the help section
//	docs_version                 the version of the Django documentation, "6.0"
//	more                         the hint to turn DEBUG on
//
// Without the template of that name in the project, it renders Django's
// built-in page with an engine of its own, so the page does not depend on
// the template settings. A missing custom template is an error
// (ErrTemplateDoesNotExist). Nothing is written when an error is returned.
//
// Django passes the context only to its built-in page; the template of the
// project gets it too.
func CSRFFailurePage(w http.ResponseWriter, r *http.Request, e *templates.Engine, reason, templateName string, debug bool) error {
	ctx := csrfFailureContext(reason, debug)
	fallback, err := templates.New().RenderString(csrf403Template, ctx)
	if err != nil {
		return err
	}
	return errorPage(w, r, e, http.StatusForbidden, templateName, CSRFFailureTemplateName, ctx, true, fallback)
}

// csrfFailureContext returns the context of the CSRF failure page.
func csrfFailureContext(reason string, debug bool) map[string]any {
	return map[string]any{
		"title":      "Forbidden",
		"main":       "CSRF verification failed. Request aborted.",
		"reason":     reason,
		"no_referer": reason == csrf.ReasonNoReferer,
		"no_referer1": "You are seeing this message because this HTTPS site requires a " +
			"“Referer header” to be sent by your web browser, but none was " +
			"sent. This header is required for security reasons, to ensure " +
			"that your browser is not being hijacked by third parties.",
		"no_referer2": "If you have configured your browser to disable “Referer” headers, " +
			"please re-enable them, at least for this site, or for HTTPS " +
			"connections, or for “same-origin” requests.",
		"no_referer3": `If you are using the <meta name="referrer" ` +
			`content="no-referrer"> tag or including the “Referrer-Policy: ` +
			"no-referrer” header, please remove them. The CSRF protection " +
			"requires the “Referer” header to do strict referer checking. If " +
			"you’re concerned about privacy, use alternatives like " +
			`<a rel="noreferrer" …> for links to third-party sites.`,
		"no_cookie": reason == csrf.ReasonNoCSRFCookie,
		"no_cookie1": "You are seeing this message because this site requires a CSRF " +
			"cookie when submitting forms. This cookie is required for " +
			"security reasons, to ensure that your browser is not being " +
			"hijacked by third parties.",
		"no_cookie2": "If you have configured your browser to disable cookies, please " +
			"re-enable them, at least for this site, or for “same-origin” " +
			"requests.",
		"DEBUG":        debug,
		"docs_version": csrfDocsVersion,
		"more":         "More information is available with DEBUG=True.",
	}
}
