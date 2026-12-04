package checks

import "github.com/oliverhaas/djangogo/urls"

// checkURLConfig reports the warnings of the routes of the router (Django's
// check_url_config): urls.W001, W002, W003, W010 and 2_0.W001, see
// urls.Router.Check.
func checkURLConfig(ctx *Context) []Message {
	return urlWarnings(ctx.URLs.Check())
}

// checkURLNamespacesUnique reports an instance namespace that more than one
// include uses (urls.W005, Django's check_url_namespaces_unique).
func checkURLNamespacesUnique(ctx *Context) []Message {
	return urlWarnings(ctx.URLs.CheckNamespaces())
}

// urlWarnings turns the warnings of a router into messages.
func urlWarnings(warnings []urls.CheckWarning) []Message {
	messages := make([]Message, 0, len(warnings))
	for _, w := range warnings {
		messages = append(messages, Warning(w.Msg, ID(w.ID)))
	}
	return messages
}
