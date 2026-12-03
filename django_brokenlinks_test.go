package djangogo

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/mail"
)

// brokenLinkClient returns a client of an application without routes, with
// the managers of Django's BrokenLinkEmailsMiddlewareTest and
// Application.BrokenLinkEmails added with Use. The mail goes to the locmem
// outbox.
func brokenLinkClient(t *testing.T, s conf.Settings) *djangotest.Client {
	t.Helper()
	s.AllowedHosts = []string{djangotest.DefaultHost}
	s.Managers = []string{"manager@example.com"}
	app := newWiredApp(t, s)
	djangotest.LocmemMail(t)
	app.Use(app.BrokenLinkEmails())
	return djangotest.NewClient(t, app.Handler)
}

// No Django test exists: the middleware of the application mails the
// managers about a 404 of the router, with the settings
// IGNORABLE_404_URLS and DEBUG.
func TestApplicationBrokenLinkEmails(t *testing.T) {
	referer := djangotest.Header("Referer", "http://testserver/start/")

	client := brokenLinkClient(t, conf.Settings{Ignorable404URLs: []*regexp.Regexp{regexp.MustCompile(`\.php$`)}})
	djangotest.AssertStatus(t, client.Get("/missing/", referer), http.StatusNotFound)
	djangotest.AssertEqual(t, len(mail.Outbox()), 1)
	djangotest.AssertEqual(t, mail.Outbox()[0].Subject, "[Django] Broken INTERNAL link on testserver")
	djangotest.AssertSequenceEqual(t, mail.Outbox()[0].To, []string{"manager@example.com"})

	djangotest.AssertStatus(t, client.Get("/wp-login.php", referer), http.StatusNotFound)
	djangotest.AssertEqual(t, len(mail.Outbox()), 1)

	client = brokenLinkClient(t, conf.Settings{Debug: true})
	djangotest.AssertStatus(t, client.Get("/missing/", referer), http.StatusNotFound)
	djangotest.AssertEqual(t, len(mail.Outbox()), 0)
}
