package flatpages

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/sites"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// urlPattern is the pattern of the URL of a flat page in FlatpageForm.
var urlPattern = regexp.MustCompile(`^[-\w/.~]+$`)

// The help texts of the URL field, with and without the trailing slash.
const (
	helpTrailingSlash   = "Example: “/about/contact/”. Make sure to have leading and trailing slashes."
	helpNoTrailingSlash = "Example: “/about/contact”. Make sure to have a leading slash."
)

// FormOptions returns the options of a model form of FlatPage, Django's
// FlatpageForm. The URL field takes letters, digits, dots, underscores,
// dashes, slashes and tildes, and the URL needs a leading slash. With
// trailingSlash, Django's APPEND_SLASH with CommonMiddleware, it needs a
// trailing slash too. A URL that another page of one of the selected sites
// has is an error of the form. page is the page that the form edits, nil for
// a new page. Select the fields with forms.WithFields; NewForm selects all
// of them.
func FormOptions(db *orm.DB, page *FlatPage, trailingSlash bool) []forms.ModelFormOption {
	help := helpNoTrailingSlash
	if trailingSlash {
		help = helpTrailingSlash
	}
	url := forms.NewRegexField(urlPattern,
		forms.Label("URL"),
		forms.MaxLength(100),
		forms.HelpText(help),
		forms.ErrorMessages(map[string]string{
			"invalid": "This value must contain only letters, numbers, dots, underscores, dashes, slashes or tildes.",
		}),
	)
	return []forms.ModelFormOption{
		forms.WithFormField("url", url),
		forms.WithQuerySet("sites", orm.Query[sites.Site](db)),
		forms.WithCleanField("url", func(_ *forms.Form, value any) (any, error) {
			return cleanURL(value, trailingSlash)
		}),
		forms.WithClean(func(f *forms.Form) error { return checkDuplicateURL(db, page, f) }),
	}
}

// NewForm returns a model form of page with every field of FlatPage and the
// options of FormOptions, Django's FlatpageForm. page is nil for a new page.
// opts apply after them.
func NewForm(db *orm.DB, page *FlatPage, trailingSlash bool, opts ...forms.ModelFormOption) *forms.ModelForm[FlatPage] {
	base := slices.Concat([]forms.ModelFormOption{forms.WithFields(forms.AllFields)}, FormOptions(db, page, trailingSlash), opts)
	mf := forms.NewModelForm[FlatPage](db, base...)
	if page != nil {
		mf = mf.WithInstance(page)
	}
	return mf
}

// cleanURL checks the slashes of the URL of a page.
func cleanURL(value any, trailingSlash bool) (any, error) {
	url, _ := value.(string)
	if !strings.HasPrefix(url, "/") {
		return nil, forms.NewValidationError("URL is missing a leading slash.", "missing_leading_slash")
	}
	if trailingSlash && !strings.HasSuffix(url, "/") {
		return nil, forms.NewValidationError("URL is missing a trailing slash.", "missing_trailing_slash")
	}
	return url, nil
}

// checkDuplicateURL reports the first selected site that has a page other
// than page with the URL of the form.
func checkDuplicateURL(db *orm.DB, page *FlatPage, f *forms.Form) error {
	cleaned := f.CleanedData()
	url, _ := cleaned["url"].(string)
	selected, _ := cleaned["sites"].([]*sites.Site)
	if len(selected) == 0 {
		return nil
	}
	sameURL := orm.Query[FlatPage](db).Filter("url", url)
	if page != nil && page.ID != 0 {
		sameURL = sameURL.Exclude("pk", page.ID)
	}
	for _, site := range selected {
		exists, err := sameURL.Filter("sites", site.ID).Exists(f.Context())
		if err != nil {
			return fmt.Errorf("flatpages: look up the URL %q: %w", url, err)
		}
		if exists {
			return forms.NewValidationError("Flatpage with url %(url)s already exists for site %(site)s", "duplicate_url",
				map[string]any{"url": url, "site": site.String()})
		}
	}
	return nil
}

// Admin returns the admin of FlatPage, Django's FlatPageAdmin: the form of
// FormOptions, the URL, the title, the content and the sites first and the
// advanced options in a folded group, a changelist that shows the URL and
// the title, filters by site and by registration and searches the URL and
// the title. trailingSlash is the one of FormOptions.
func Admin(db *orm.DB, trailingSlash bool) admin.ModelAdmin {
	return admin.ModelAdmin{
		GetFormOptions: func(_ *http.Request, obj any) []forms.ModelFormOption {
			page, _ := obj.(*FlatPage)
			return FormOptions(db, page, trailingSlash)
		},
		Fieldsets: []admin.Fieldset{
			{Fields: []any{"url", "title", "content", "sites"}},
			{
				Name:    "Advanced options",
				Classes: []string{"collapse"},
				Fields:  []any{"registration_required", "template_name"},
			},
		},
		ListDisplay:  []string{"url", "title"},
		ListFilter:   []any{"sites", "registration_required"},
		SearchFields: []string{"url", "title"},
	}
}
