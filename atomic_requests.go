package djangogo

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/internal/reqlog"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/urls"
	"github.com/oliverhaas/djangogo/views"
)

// errViewFailed rolls back the transaction of a view that returned an error.
var errViewFailed = errors.New("djangogo: the view returned an error")

// atomicAliases returns the aliases of the open databases whose settings set
// AtomicRequests, sorted.
func (a *Application) atomicAliases() []string {
	var aliases []string
	if a.DB != nil && a.Settings.DefaultDatabase().AtomicRequests {
		aliases = append(aliases, conf.DefaultDatabaseAlias)
	}
	for alias, db := range a.Settings.Databases {
		if alias != conf.DefaultDatabaseAlias && db.AtomicRequests && a.databases[alias] != nil {
			aliases = append(aliases, alias)
		}
	}
	slices.Sort(aliases)
	return aliases
}

// atomicViews returns the middleware that runs the view of every request in a
// transaction on each database with AtomicRequests, Django's
// BaseHandler.make_view_atomic, or nil when no database sets it. A view that
// orm.NonAtomicRequests exempts on an alias runs outside the transaction of
// that database.
func (a *Application) atomicViews() func(http.Handler) http.Handler {
	aliases := a.atomicAliases()
	if len(aliases) == 0 {
		return nil
	}
	return urls.WrapViews(func(view http.Handler, _ *urls.ResolverMatch) http.Handler {
		exempt := orm.NonAtomicAliases(view)
		dbs := make([]*orm.DB, 0, len(aliases))
		for _, alias := range aliases {
			if !slices.Contains(exempt, alias) {
				dbs = append(dbs, a.Database(alias))
			}
		}
		if len(dbs) == 0 {
			return view
		}
		return &atomicView{app: a, view: view, dbs: dbs}
	})
}

// atomicView runs a view in a transaction on each of its databases. The
// transaction commits when the view succeeds and rolls back when the view
// returns an error (views.ServeError gets it) or panics.
//
// The response waits in a buffer until the transaction ends, so that a commit
// that fails is answered with a 500 in its place, as Django answers an
// exception of the commit. A view that flushes sends its response at once;
// a failed commit is then only logged.
type atomicView struct {
	app  *Application
	view http.Handler
	dbs  []*orm.DB
}

// ServeHTTP serves the view in the transaction.
func (h *atomicView) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r, viewErr := views.TrackErrors(r)
	buf := newResponseBuffer(w)
	err := atomicAll(r.Context(), h.dbs, func(ctx context.Context) error {
		h.view.ServeHTTP(buf, r.WithContext(ctx))
		if viewErr() != nil {
			return errViewFailed
		}
		return nil
	})
	switch {
	case err == nil || errors.Is(err, errViewFailed):
		buf.send()
	case buf.sent:
		reqlog.Response(r, http.StatusInternalServerError, err, "Internal Server Error: %s", urls.RequestPath(r))
	default:
		views.ServeError(w, r, h.app.Templates, err)
	}
}

// atomicAll runs fn in an atomic block on each of dbs, the first one
// outermost.
func atomicAll(ctx context.Context, dbs []*orm.DB, fn func(ctx context.Context) error) error {
	if len(dbs) == 0 {
		return fn(ctx)
	}
	return dbs[0].Atomic(ctx, func(ctx context.Context) error {
		return atomicAll(ctx, dbs[1:], fn)
	})
}

// responseBuffer holds the response of a view until the transaction of the
// view ends. A flush sends what it holds and lets the rest of the response
// through.
type responseBuffer struct {
	w      http.ResponseWriter
	header http.Header
	status int
	body   bytes.Buffer
	// sent is set once the response went to w.
	sent bool
}

// newResponseBuffer returns a buffer for the response to w, with a copy of
// the headers w has so far.
func newResponseBuffer(w http.ResponseWriter) *responseBuffer {
	return &responseBuffer{w: w, header: w.Header().Clone()}
}

// Header returns the headers of the response.
func (b *responseBuffer) Header() http.Header {
	if b.sent {
		return b.w.Header()
	}
	return b.header
}

// WriteHeader keeps the status of the response. An informational status
// goes out at once, as net/http sends it.
func (b *responseBuffer) WriteHeader(status int) {
	switch {
	case b.sent:
		b.w.WriteHeader(status)
	case status >= 100 && status < 200:
		b.copyHeader()
		b.w.WriteHeader(status)
	case b.status == 0:
		b.status = status
	}
}

// Write keeps p for the body of the response.
func (b *responseBuffer) Write(p []byte) (int, error) {
	if b.sent {
		return b.w.Write(p)
	}
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(p)
}

// FlushError sends the response so far, and the rest as it is written.
func (b *responseBuffer) FlushError() error {
	b.send()
	return http.NewResponseController(b.w).Flush()
}

// Flush is FlushError for the http.Flusher interface.
func (b *responseBuffer) Flush() {
	// A flush that fails leaves the response as it was, as for net/http.
	_ = b.FlushError()
}

// Unwrap returns the writer of the response, for http.ResponseController.
func (b *responseBuffer) Unwrap() http.ResponseWriter { return b.w }

// send writes the held response to w, once.
func (b *responseBuffer) send() {
	if b.sent {
		return
	}
	b.sent = true
	b.copyHeader()
	if b.status != 0 {
		b.w.WriteHeader(b.status)
	}
	if b.body.Len() > 0 {
		// A client that went away is no error of the view.
		_, _ = b.w.Write(b.body.Bytes())
	}
}

// copyHeader makes the headers of w those of the buffer.
func (b *responseBuffer) copyHeader() {
	dst := b.w.Header()
	clear(dst)
	maps.Copy(dst, b.header)
}
