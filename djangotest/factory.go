package djangotest

import (
	"net/http"
)

// RequestFactory builds requests without serving them, the counterpart of
// django.test.RequestFactory. Pass a request to a view to test the view
// alone, without the middleware and the URL configuration:
//
//	rf := djangotest.NewRequestFactory(t)
//	rec := httptest.NewRecorder()
//	myView(rec, rf.Get("/somewhere/"))
//
// A request has the host, headers, cookies and query string that a Client
// with the same options would send. Unlike a Client request, it is subject to
// CSRF checks, as in Django.
type RequestFactory struct {
	c *Client
}

// NewRequestFactory returns a RequestFactory. It accepts the options of
// NewClient; WithHost, WithHeader and WithJSONEncoder apply to the requests.
func NewRequestFactory(t TB, opts ...ClientOption) *RequestFactory {
	t.Helper()
	return &RequestFactory{c: NewClient(t, nil, opts...)}
}

// Get builds a GET request.
func (f *RequestFactory) Get(path string, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(http.MethodGet, path, nil, "", opts)
}

// Head builds a HEAD request.
func (f *RequestFactory) Head(path string, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(http.MethodHead, path, nil, "", opts)
}

// Options builds an OPTIONS request.
func (f *RequestFactory) Options(path string, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(http.MethodOptions, path, nil, "", opts)
}

// Trace builds a TRACE request.
func (f *RequestFactory) Trace(path string, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(http.MethodTrace, path, nil, "", opts)
}

// Post builds a POST request, with a body encoded as Client.Post encodes it.
func (f *RequestFactory) Post(path string, data any, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(http.MethodPost, path, data, FormContentType, opts)
}

// Put builds a PUT request, with a body encoded as Client.Put encodes it.
func (f *RequestFactory) Put(path string, data any, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(http.MethodPut, path, data, octetStream, opts)
}

// Patch builds a PATCH request, with a body encoded as Client.Patch encodes
// it.
func (f *RequestFactory) Patch(path string, data any, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(http.MethodPatch, path, data, octetStream, opts)
}

// Delete builds a DELETE request, with a body encoded as Client.Delete
// encodes it.
func (f *RequestFactory) Delete(path string, data any, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(http.MethodDelete, path, data, octetStream, opts)
}

// Request builds a request with an arbitrary method (Django's generic), with
// a body encoded as Client.Request encodes it.
func (f *RequestFactory) Request(method, path string, data any, opts ...RequestOption) *http.Request {
	f.c.t.Helper()
	return f.build(method, path, data, octetStream, opts)
}

// SetCookie stores a cookie that is sent with every following request
// (Django's factory.cookies).
func (f *RequestFactory) SetCookie(cookie *http.Cookie) {
	f.c.SetCookie(cookie)
}

// build encodes the body and builds the request.
func (f *RequestFactory) build(method, path string, data any, defaultContentType string, opts []RequestOption) *http.Request {
	f.c.t.Helper()
	body, contentType, rc := f.c.prepare(method, path, data, defaultContentType, opts)
	return f.c.newRequest(method, path, body, contentType, rc)
}
