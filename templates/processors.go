package templates

import (
	"net"
	"net/http"
	"slices"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/timezone"
	"github.com/oliverhaas/djangogo/urls"
)

// RequestProcessor is Django's context processor "request": it adds the
// variable request, a view of the current request with Django's attribute
// names:
//
//	request.path             /articles/2024/, after the script name
//	                         (urls.RequestPath)
//	request.path_info        the path without the script name
//	request.get_full_path    /articles/2024/?page=2
//	request.method           GET
//	request.scheme           http or https
//	request.is_secure        whether the request came over HTTPS
//	                         (middleware.RequestIsSecure)
//	request.get_host         the host the AllowedHosts middleware validated,
//	                         else the Host header
//	request.GET.page         a query parameter (the last value given)
//	request.POST.title       a form parameter (the last value given)
//	request.COOKIES.name     a cookie value
//	request.headers.Accept   a header, by its canonical name
//	request.resolver_match   url_name, view_name, app_name, namespace,
//	                         route, kwargs and args of the matched route
//
// Add it with Engine.AddContextProcessor; it runs for RenderRequest.
func RequestProcessor(r *http.Request) map[string]any {
	return map[string]any{"request": requestView(r)}
}

// requestView builds the template view of r. The parts that cost something to
// compute are functions, which a template calls by naming them.
func requestView(r *http.Request) map[string]any {
	secure := middleware.RequestIsSecure(r)
	scheme := "http"
	if secure {
		scheme = "https"
	}
	return map[string]any{
		"path":          urls.RequestPath(r),
		"path_info":     r.URL.Path,
		"method":        r.Method,
		"scheme":        scheme,
		"is_secure":     secure,
		"get_host":      requestHost(r),
		"get_full_path": func() string { return middleware.FullPath(r, false) },
		"GET":           func() map[string]string { return lastValues(r.URL.Query()) },
		"POST":          func() map[string]string { return postValues(r) },
		"COOKIES":       func() map[string]string { return cookieValues(r) },
		"headers":       func() map[string]string { return lastValues(r.Header) },
		"resolver_match": func() map[string]any {
			return resolverMatchView(urls.Match(r))
		},
	}
}

// requestHost returns the host of r, Django's get_host: the host the
// AllowedHosts middleware validated, else the Host header.
func requestHost(r *http.Request) string {
	if host, ok := middleware.ValidatedHost(r); ok {
		return host
	}
	return r.Host
}

// lastValues flattens a multi-value map to the last value of each key, which
// is what a Django QueryDict gives for a plain key lookup.
func lastValues(values map[string][]string) map[string]string {
	out := make(map[string]string, len(values))
	for k, v := range values {
		if len(v) > 0 {
			out[k] = v[len(v)-1]
		}
	}
	return out
}

// postValues returns the form parameters of the request body, Django's
// request.POST, read with files.ParseForm. A body that does not parse gives
// none.
func postValues(r *http.Request) map[string]string {
	values, _, err := files.ParseForm(r)
	if err != nil {
		return map[string]string{}
	}
	return lastValues(values)
}

// cookieValues returns the cookies of the request by name.
func cookieValues(r *http.Request) map[string]string {
	cookies := r.Cookies()
	out := make(map[string]string, len(cookies))
	for _, c := range cookies {
		out[c.Name] = c.Value
	}
	return out
}

// resolverMatchView returns the template view of a resolver match, nil when
// the request did not come through a router.
func resolverMatchView(m *urls.ResolverMatch) map[string]any {
	if m == nil {
		return nil
	}
	return map[string]any{
		"url_name":   m.URLName,
		"view_name":  m.ViewName,
		"app_name":   m.AppName(),
		"app_names":  m.AppNames,
		"namespace":  m.Namespace(),
		"namespaces": m.Namespaces,
		"route":      m.Route,
		"kwargs":     map[string]any(m.Kwargs),
		"args":       m.Args,
	}
}

// TimeZoneProcessor adds TIME_ZONE, the name of the current time zone of
// the request, Django's django.template.context_processors.tz. Add it with
// Engine.AddContextProcessor; it runs for RenderRequest.
func TimeZoneProcessor(r *http.Request) map[string]any {
	return map[string]any{"TIME_ZONE": timezone.CurrentName(r.Context())}
}

// StaticProcessor is Django's context processor "static": it adds STATIC_URL,
// the prefix {% static %} uses (StaticBase).
func StaticProcessor(*http.Request) map[string]any {
	return map[string]any{"STATIC_URL": StaticBase}
}

// MediaProcessor returns Django's context processor "media": it adds
// MEDIA_URL, the URL prefix of the uploaded files, which is mediaURL.
func MediaProcessor(mediaURL string) ContextProcessor {
	return func(*http.Request) map[string]any {
		return map[string]any{"MEDIA_URL": mediaURL}
	}
}

// DebugProcessor returns Django's context processor "debug". It adds
// debug = true when debug is on and the request comes from one of
// internalIPs (Django's INTERNAL_IPS), and nothing otherwise, so a template
// can show diagnostics to developers only. It also adds sql_queries, the
// statements of the orm.QueryLog of the request so far, each a map with
// "sql" and "time" as in Django. The template reads them each time it
// uses the variable, so a later use sees the statements that ran in
// between.
func DebugProcessor(debug bool, internalIPs ...string) ContextProcessor {
	return func(r *http.Request) map[string]any {
		if !debug || !slices.Contains(internalIPs, remoteIP(r)) {
			return nil
		}
		log := orm.QueryLogFrom(r.Context())
		return map[string]any{"debug": true, "sql_queries": func() []map[string]any {
			if log == nil {
				return nil
			}
			queries := log.Queries()
			out := make([]map[string]any, len(queries))
			for i, q := range queries {
				out[i] = map[string]any{"sql": q.SQL, "time": q.Time}
			}
			return out
		}}
	}
}

// remoteIP returns the address of the peer without the port.
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
