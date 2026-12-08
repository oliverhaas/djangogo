package blog

import "github.com/oliverhaas/djangogo/contrib/admin"

// RegisterAdmin registers the models of the app with the admin site, Django's
// admin.py.
func (*App) RegisterAdmin(site *admin.AdminSite) {
	admin.Register[Author](site, admin.ModelAdmin{
		ListDisplay:  []string{"name", "email"},
		SearchFields: []string{"name"},
	})
	admin.Register[Tag](site, admin.ModelAdmin{})
	admin.Register[Post](site, admin.ModelAdmin{
		ListDisplay:       []string{"title", "author", "published", "created_at"},
		ListFilter:        []any{"published", "author"},
		ListSelectRelated: []string{"author"},
		SearchFields:      []string{"title"},
		RawIDFields:       []string{"author"},
	})
	admin.Register[Comment](site, admin.ModelAdmin{
		ListDisplay:       []string{"name", "post", "created_at"},
		ListSelectRelated: []string{"post"},
		RawIDFields:       []string{"post"},
	})
}
