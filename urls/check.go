package urls

import (
	"fmt"
	"slices"
	"strings"
)

// CheckWarning is one finding of the system checks of a router, a warning
// with Django's id and text. Package checks reports it as a checks.Warning.
type CheckWarning struct {
	// ID identifies the warning, for example "urls.W002".
	ID string
	// Msg describes the problem.
	Msg string
}

// Check returns the warnings of the routes and includes of the router,
// Django's check_url_config:
//
//   - urls.W001: an include whose expression ends with '$'.
//   - urls.W002: an expression that starts with '/' while AppendSlash is on.
//   - urls.W003: a route name with a ':'.
//   - urls.W010: a route with an unmatched '<' or '>'.
//   - 2_0.W001: a route that contains '(?P<', starts with '^' or ends with
//     '$', the syntax of an expression.
//
// An include is checked itself only when nothing below it has a warning, as
// in Django.
//
// Go: a route that starts with '/' is a ServeMux pattern, whose slash is not
// part of the route, so urls.W002 applies to expressions only.
func (rt *Router) Check() []CheckWarning {
	if rt == nil || rt.root == nil {
		return nil
	}
	var warnings []CheckWarning
	for _, n := range rt.root.children {
		warnings = append(warnings, rt.checkNode(n)...)
	}
	return warnings
}

// checkNode is the check of Django's URLPattern for a route and of its
// URLResolver for an include.
func (rt *Router) checkNode(n *node) []CheckWarning {
	if n.leaf != nil {
		var warnings []CheckWarning
		if strings.Contains(n.leaf.name, ":") {
			warnings = append(warnings, CheckWarning{
				ID: "urls.W003",
				Msg: fmt.Sprintf("Your URL pattern %s has a name including a ':'. Remove the colon, to "+
					"avoid ambiguous namespace references.", describePattern(n.pat, n.leaf.name)),
			})
		}
		return append(warnings, rt.checkPattern(n.pat, n.leaf.name, true)...)
	}
	var warnings []CheckWarning
	for _, child := range n.children {
		warnings = append(warnings, rt.checkNode(child)...)
	}
	if len(warnings) > 0 {
		return warnings
	}
	return rt.checkPattern(n.pat, "", false)
}

// checkPattern is the check of Django's RegexPattern for an expression and of
// its RoutePattern for a route. name is the name of a route, empty for an
// include; endpoint is false for an include.
func (rt *Router) checkPattern(p *compiledPattern, name string, endpoint bool) []CheckWarning {
	description := describePattern(p, name)
	var warnings []CheckWarning
	if p.isRegex {
		expr := p.display
		if rt.AppendSlash && (strings.HasPrefix(expr, "/") || strings.HasPrefix(expr, "^/") ||
			strings.HasPrefix(expr, `^\/`)) && !strings.HasSuffix(expr, "/") {
			warnings = append(warnings, CheckWarning{
				ID: "urls.W002",
				Msg: fmt.Sprintf("Your URL pattern %s has a route beginning with a '/'. Remove this "+
					"slash as it is unnecessary. If this pattern is targeted in an "+
					"include(), ensure the include() pattern has a trailing '/'.", description),
			})
		}
		if !endpoint && strings.HasSuffix(expr, "$") && !strings.HasSuffix(expr, `\$`) {
			warnings = append(warnings, CheckWarning{
				ID: "urls.W001",
				Msg: fmt.Sprintf("Your URL pattern %s uses include with a route ending with a '$'. "+
					"Remove the dollar from the route to avoid problems including "+
					"URLs.", description),
			})
		}
		return warnings
	}
	route := p.display
	warnings = append(warnings, unmatchedBrackets(route, description)...)
	if strings.Contains(route, "(?P<") || strings.HasPrefix(route, "^") || strings.HasSuffix(route, "$") {
		warnings = append(warnings, CheckWarning{
			ID: "2_0.W001",
			Msg: fmt.Sprintf("Your URL pattern %s has a route that contains '(?P<', begins "+
				"with a '^', or ends with a '$'. This was likely an oversight "+
				"when migrating to django.urls.path().", description),
		})
	}
	return warnings
}

// unmatchedBrackets returns a urls.W010 warning for every '>' without a '<'
// before it and one for the '<' left open at the end of route, Django's
// RoutePattern._check_pattern_unmatched_angle_brackets.
func unmatchedBrackets(route, description string) []CheckWarning {
	var warnings []CheckWarning
	warn := func(bracket string) {
		warnings = append(warnings, CheckWarning{
			ID:  "urls.W010",
			Msg: fmt.Sprintf("Your URL pattern %s has an unmatched '%s' bracket.", description, bracket),
		})
	}
	open := 0
	for _, r := range route {
		switch r {
		case '<':
			open++
		case '>':
			open--
			if open < 0 {
				warn(">")
				open = 0
			}
		}
	}
	if open > 0 {
		warn("<")
	}
	return warnings
}

// describePattern formats a pattern for a warning, Django's
// CheckURLMixin.describe: the route or the expression in quotes and the name
// of a named route.
func describePattern(p *compiledPattern, name string) string {
	description := "'" + p.display + "'"
	if name != "" {
		description += " [name='" + name + "']"
	}
	return description
}

// CheckNamespaces returns a urls.W005 warning for every instance namespace
// that more than one include of the router uses at the same place in the
// tree, Django's check_url_namespaces_unique. A nested namespace counts with
// the namespaces above it, as "outer:inner".
func (rt *Router) CheckNamespaces() []CheckWarning {
	if rt == nil || rt.root == nil {
		return nil
	}
	counts := make(map[string]int)
	var order []string
	for _, ns := range loadAllNamespaces(rt.root, nil) {
		if counts[ns] == 0 {
			order = append(order, ns)
		}
		counts[ns]++
	}
	var warnings []CheckWarning
	for _, ns := range order {
		if counts[ns] > 1 {
			warnings = append(warnings, CheckWarning{
				ID: "urls.W005",
				Msg: fmt.Sprintf("URL namespace '%s' isn't unique. You may not be able to reverse "+
					"all URLs in this namespace", ns),
			})
		}
	}
	return warnings
}

// loadAllNamespaces lists the namespaces of the includes below n, Django's
// _load_all_namespaces: those of the direct children first, then those
// further down, each joined with the namespaces of parents.
func loadAllNamespaces(n *node, parents []string) []string {
	var namespaces []string
	for _, child := range n.children {
		if child.leaf == nil && child.namespace != "" {
			namespaces = append(namespaces, strings.Join(append(slices.Clone(parents), child.namespace), ":"))
		}
	}
	for _, child := range n.children {
		if child.leaf != nil {
			continue
		}
		current := parents
		if child.namespace != "" {
			current = append(slices.Clone(parents), child.namespace)
		}
		namespaces = append(namespaces, loadAllNamespaces(child, current)...)
	}
	return namespaces
}
