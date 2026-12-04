package urls

import (
	"net/http"
	"slices"
)

// ViewInfo describes one route of a Router, an entry of the list that
// Django's admindocs builds with extract_views_from_urlpatterns.
type ViewInfo struct {
	// Handler is the handler of the route.
	Handler http.Handler
	// Pattern is the route with the patterns of its includes in front, each
	// as written, as Django's str(pattern).
	Pattern string
	// Namespaces are the instance namespaces of the includes the route sits
	// in, outermost first. It is nil for a route outside a namespace.
	Namespaces []string
	// Name is the name of the route, empty for a route without one.
	Name string
}

// Views lists the routes of the router in declaration order, with the
// prefixes and namespaces of their includes.
func (rt *Router) Views() []ViewInfo {
	if rt == nil || rt.root == nil {
		return nil
	}
	return appendViews(nil, rt.root.children, "", nil)
}

// appendViews appends the routes of nodes and of the includes among them,
// whose patterns start with base and whose namespaces start with ns.
func appendViews(out []ViewInfo, nodes []*node, base string, ns []string) []ViewInfo {
	for _, n := range nodes {
		pattern := base + n.pat.display
		if n.leaf == nil {
			sub := ns
			if n.namespace != "" {
				sub = append(slices.Clone(ns), n.namespace)
			}
			out = appendViews(out, n.children, pattern, sub)
			continue
		}
		out = append(out, ViewInfo{
			Handler:    n.leaf.handler,
			Pattern:    pattern,
			Namespaces: slices.Clone(ns),
			Name:       n.leaf.name,
		})
	}
	return out
}

// Router returns the Router that matched the request, nil for a match that
// a Router did not serve. Django's admindocs reads the URLconf of the request
// this way.
func (m *ResolverMatch) Router() *Router {
	return m.router
}
