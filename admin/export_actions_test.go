package admin

import "net/http"

// ActionNames returns the names of the actions of the model app.slug of site
// that the user of r can run, Django's ModelAdmin.get_actions.
func ActionNames(site *AdminSite, app, slug string, r *http.Request) []string {
	var names []string
	for _, a := range site.allowedActions(r, testEntry(site, app, slug)) {
		names = append(names, a.Name)
	}
	return names
}

// BaseActions returns the names and the descriptions of the actions of the
// model app.slug of site before the permission filter, Django's
// ModelAdmin._get_base_actions.
func BaseActions(site *AdminSite, app, slug string) (names, descriptions []string) {
	for _, a := range site.baseActions(testEntry(site, app, slug)) {
		names = append(names, a.Name)
		descriptions = append(descriptions, a.description())
	}
	return names, descriptions
}
