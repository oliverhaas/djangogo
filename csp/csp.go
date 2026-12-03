// Package csp adds Content Security Policy headers to responses. It is
// Django's CSP support: the constants and policy builder of
// django.utils.csp, ContentSecurityPolicyMiddleware, the decorators
// csp_override and csp_report_only_override, and the context processor
// django.template.context_processors.csp.
//
// A policy maps directive names to their values:
//
//	csp.Policy{
//		"default-src": {csp.Self},
//		"script-src":  {csp.Self, csp.Nonce},
//	}
//
// The settings SecureCSP and SecureCSPReportOnly are the policies of the
// Content-Security-Policy and Content-Security-Policy-Report-Only headers
// that Middleware adds to every response.
package csp

import (
	"crypto/rand"
	"encoding/base64"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// The names of the two headers.
const (
	// HeaderEnforce is the header of a policy that the browser enforces.
	HeaderEnforce = "Content-Security-Policy"
	// HeaderReportOnly is the header of a policy whose violations the
	// browser only reports.
	HeaderReportOnly = "Content-Security-Policy-Report-Only"
)

// The quoted keywords of the CSP specification, and the nonce placeholder.
const (
	None           = "'none'"
	ReportSample   = "'report-sample'"
	Self           = "'self'"
	StrictDynamic  = "'strict-dynamic'"
	UnsafeEval     = "'unsafe-eval'"
	UnsafeHashes   = "'unsafe-hashes'"
	UnsafeInline   = "'unsafe-inline'"
	WasmUnsafeEval = "'wasm-unsafe-eval'"

	// Nonce is a placeholder value that BuildPolicy replaces with the nonce
	// of the request, 'nonce-<value>'. It is dropped when the request has
	// no nonce or its nonce was never used.
	Nonce = "<CSP_NONCE_SENTINEL>"
)

// Policy maps the directives of a policy to their values, Django's
// SECURE_CSP mapping. A directive without values is left out. A directive
// that takes no value, such as upgrade-insecure-requests, lists the empty
// string, the counterpart of Django's True:
//
//	csp.Policy{"upgrade-insecure-requests": {""}}
type Policy map[string][]string

// BuildPolicy returns the header value of p. Each Nonce value becomes
// 'nonce-<nonce>', or is dropped when nonce is empty. The directives are
// sorted by name, since a Go map has no order, so that the header is the same
// on every request.
func BuildPolicy(p Policy, nonce string) string {
	names := make([]string, 0, len(p))
	for name := range p {
		names = append(names, name)
	}
	slices.Sort(names)

	directives := make([]string, 0, len(names))
	for _, name := range names {
		values := make([]string, 0, len(p[name]))
		for _, v := range p[name] {
			switch {
			case v != Nonce:
				values = append(values, v)
			case nonce != "":
				values = append(values, "'nonce-"+nonce+"'")
			}
		}
		if len(values) == 0 {
			continue
		}
		directives = append(directives, strings.TrimRight(name+" "+strings.Join(values, " "), " "))
	}
	return strings.Join(directives, "; ")
}

// GenerateNonce returns a new random nonce: 16 random bytes in URL-safe
// base64 without padding, 22 characters, as Python's secrets.token_urlsafe(16)
// makes them.
func GenerateNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // It never returns an error.
	return base64.RawURLEncoding.EncodeToString(b)
}

// LazyNonce is the nonce of one request. It is made on the first call of
// String, so that a response whose page uses no nonce gets a policy without
// one. It is safe for concurrent use.
type LazyNonce struct {
	once      sync.Once
	value     string
	generated atomic.Bool
}

// String returns the nonce, making it on the first call.
func (n *LazyNonce) String() string {
	n.once.Do(func() {
		n.value = GenerateNonce()
		n.generated.Store(true)
	})
	return n.value
}

// Generated reports whether String made the nonce already, the truth value of
// Django's LazyNonce. A library can add a nonce to its markup only when the
// page uses one.
func (n *LazyNonce) Generated() bool { return n.generated.Load() }
