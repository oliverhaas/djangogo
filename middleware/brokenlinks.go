package middleware

import (
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/oliverhaas/djangogo/mail"
)

// BrokenLinkEmailsOptions configures BrokenLinkEmails.
type BrokenLinkEmailsOptions struct {
	// Debug turns the mail off, as DEBUG does in Django.
	Debug bool
	// AppendSlash is APPEND_SLASH. With it, a 404 for a URL that ends in a
	// slash, whose referer is the same URL without the slash, sends no mail:
	// the 404 follows the redirect that added the slash.
	AppendSlash bool
	// IgnorableURLs is IGNORABLE_404_URLS: a 404 for a URL, the path with
	// the query string, that one of them matches sends no mail.
	IgnorableURLs []*regexp.Regexp
	// Ignore names more requests whose 404 sends no mail, besides those that
	// BrokenLinkEmails ignores itself. It gets the URL, the host and the
	// referer of the request. It is the is_ignorable_request of a subclass of
	// Django's middleware that calls super first. nil ignores nothing more.
	Ignore func(r *http.Request, uri, domain, referer string) bool
	// Send sends the mail. nil means mail.MailManagers. An error is dropped,
	// as Django's fail_silently=True drops it.
	Send func(subject, message string) error
}

// BrokenLinkEmails is Django's BrokenLinkEmailsMiddleware: for a 404 response
// to a request that came from a link, it sends a mail to the managers. The
// subject is "Broken link on <host>", or "Broken INTERNAL link on <host>" when
// the referer is a page of the same host, and the message names the referer,
// the URL, the user agent and the IP address of the client.
//
// A 404 sends no mail when the request has no Referer header, when its
// referer is the URL itself (some robots send that), when its referer is a
// page of another host with a query string (a search engine), when an entry
// of IgnorableURLs matches its URL, or for the redirect of AppendSlash. Add it
// with Application.Use, so that it sees the 404 responses of the router.
func BrokenLinkEmails(opts BrokenLinkEmailsOptions) func(http.Handler) http.Handler {
	send := opts.Send
	if send == nil {
		send = func(subject, message string) error { return mail.MailManagers(subject, message) }
	}
	return func(next http.Handler) http.Handler {
		if opts.Debug {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rw := newResponseWriter(w, nil)
			next.ServeHTTP(rw, r)
			if rw.statusCode() != http.StatusNotFound {
				return
			}
			domain, ok := ValidatedHost(r)
			if !ok {
				domain = r.Host
			}
			uri := FullPath(r, false)
			referer := r.Header.Get("Referer")
			if opts.isIgnorable(uri, domain, referer) || opts.Ignore != nil && opts.Ignore(r, uri, domain, referer) {
				return
			}
			internal := ""
			if isInternalReferer(domain, referer) {
				internal = "INTERNAL "
			}
			subject := fmt.Sprintf("Broken %slink on %s", internal, domain)
			userAgent := "<none>"
			if v := r.Header.Values("User-Agent"); len(v) > 0 {
				userAgent = v[0]
			}
			message := fmt.Sprintf("Referrer: %s\nRequested URL: %s\nUser agent: %s\nIP address: %s\n",
				referer, uri, userAgent, remoteAddr(r))
			_ = send(subject, message)
		})
	}
}

// isIgnorable is Django's is_ignorable_request: it reports whether the 404 of
// a request with the URL, the host and the referer sends no mail.
func (o BrokenLinkEmailsOptions) isIgnorable(uri, domain, referer string) bool {
	switch {
	case referer == "":
		return true
	case o.AppendSlash && strings.HasSuffix(uri, "/") && referer == uri[:len(uri)-1]:
		// The 404 follows the redirect of APPEND_SLASH.
		return true
	case !isInternalReferer(domain, referer) && strings.Contains(referer, "?"):
		// A search engine.
		return true
	}
	// A robot that names the URL itself as the referer, with any scheme.
	if _, netloc, path := urlSplit(referer); (netloc == "" || netloc == domain) && path == uri {
		return true
	}
	for _, re := range o.IgnorableURLs {
		if re.MatchString(uri) {
			return true
		}
	}
	return false
}

// isInternalReferer is Django's is_internal_request: it reports whether the
// referer is a page of domain. Another subdomain is another host.
func isInternalReferer(domain, referer string) bool {
	return strings.HasPrefix(referer, "http://"+domain+"/") || strings.HasPrefix(referer, "https://"+domain+"/")
}

// remoteAddr returns the IP address of the client, Django's REMOTE_ADDR, or
// "<none>" without one.
func remoteAddr(r *http.Request) string {
	if r.RemoteAddr == "" {
		return "<none>"
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
