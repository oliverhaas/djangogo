// Package httpcache holds the HTTP caching headers and the conditional
// requests of Djan-Go-Go: the header helpers of django.utils.cache, the ETag
// and date functions of django.utils.http, the view decorators of
// django.views.decorators.cache, django.views.decorators.http and
// django.views.decorators.vary, and ConditionalGetMiddleware. It holds no
// cache backend.
//
// # Mapping from Django
//
//	patch_cache_control                    PatchCacheControl
//	get_max_age                            GetMaxAge
//	patch_response_headers                 PatchResponseHeaders
//	add_never_cache_headers                AddNeverCacheHeaders
//	patch_vary_headers                     PatchVaryHeaders
//	has_vary_header                        HasVaryHeader
//	set_response_etag                      SetResponseETag
//	get_conditional_response               CheckPreconditions
//	http_date, parse_http_date             HTTPDate, ParseHTTPDate
//	quote_etag, parse_etags                QuoteETag, ParseETags
//	the condition decorator                Condition
//	the etag and last_modified decorators  ETag, LastModified
//	the never_cache decorator              NeverCache
//	the cache_control decorator            CacheControl
//	the vary_on_headers decorator          VaryOnHeaders
//	the vary_on_cookie decorator           VaryOnCookie
//	ConditionalGetMiddleware               ConditionalGet
//	the conditional_page decorator         ConditionalGet
//
// The decorators and the middleware have the same shape in Go, a
// func(http.Handler) http.Handler, so ConditionalGet serves as the
// conditional_page decorator as well.
//
// A decorator that changes the response headers, such as NeverCache, does it
// right before the header is sent, which is the moment Django's decorators
// see the response. A header the view sets is there by then.
//
// The handler a decorator returns has an Unwrap() http.Handler method that
// returns the view, as functools.wraps keeps the name and the attributes of
// a Django view: urls.ResolverMatch.FuncPath names the view under the
// decorator, and a mark under it, such as csrf.Exempt, is still found.
package httpcache
